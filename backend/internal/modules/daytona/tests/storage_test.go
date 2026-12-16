package tests

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona/storage"
)

// The first read creates the installation's identity, which every later read
// returns, from this store and from a new one.
func TestStateIsCreatedOnceAndKept(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	first, err := store.State(context.Background())
	if err != nil || first.InstanceID == "" || len(first.OwnerSalt) != daytona.OwnerSaltBytes || first.Limits.Enabled {
		t.Fatalf("state = %+v, %v", first, err)
	}
	reopened, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	second, _ := reopened.State(context.Background())
	if second.InstanceID != first.InstanceID || string(second.OwnerSalt) != string(first.OwnerSalt) {
		t.Fatal("the identity changed")
	}
}

// A change that fails saves nothing, and what the store returns is a copy.
func TestUpdateStateIsAtomicAndReturnsCopies(t *testing.T) {
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	boom := errors.New("boom")
	err = store.UpdateState(ctx, func(state *daytona.State) error {
		state.Records = append(state.Records, daytona.Record{ID: "x"})
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("error = %v", err)
	}
	state, _ := store.State(ctx)
	if len(state.Records) != 0 {
		t.Fatalf("a failed change was saved: %+v", state.Records)
	}
	_ = store.UpdateState(ctx, func(s *daytona.State) error {
		s.Records = append(s.Records, daytona.Record{ID: "kept"})
		s.Limits.AllowedImages = []string{"a"}
		return nil
	})
	state, _ = store.State(ctx)
	state.Records[0].ID = "changed"
	state.Limits.AllowedImages[0] = "changed"
	state.OwnerSalt[0] ^= 0xff
	again, _ := store.State(ctx)
	if again.Records[0].ID != "kept" || again.Limits.AllowedImages[0] != "a" {
		t.Fatalf("a returned state shares memory with the store: %+v", again)
	}
}

// Concurrent changes are serialised: none is lost.
func TestConcurrentUpdatesAreNotLost(t *testing.T) {
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var group sync.WaitGroup
	for i := 0; i < 40; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			_ = store.UpdateState(context.Background(), func(state *daytona.State) error {
				state.Records = append(state.Records, daytona.Record{ID: string(rune('a' + i%26)), Name: "n"})
				return nil
			})
		}()
	}
	group.Wait()
	if state, _ := store.State(context.Background()); len(state.Records) != 40 {
		t.Fatalf("%d records, want 40", len(state.Records))
	}
}

// A file that cannot be read is an error and is left as it is, never reset.
func TestCorruptFilesAreNotReset(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{daytona.StateFile, daytona.ConnectionFile} {
		file := filepath.Join(dir, daytona.DataDirectory, name)
		if err := os.WriteFile(file, []byte("{broken"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	if _, err := store.State(ctx); err == nil {
		t.Fatal("a corrupt state was read")
	}
	if err := store.UpdateState(ctx, func(*daytona.State) error { return nil }); err == nil {
		t.Fatal("a corrupt state was updated")
	}
	if _, _, err := store.Connection(ctx); err == nil {
		t.Fatal("a corrupt connection was read")
	}
	for _, name := range []string{daytona.StateFile, daytona.ConnectionFile} {
		raw, _ := os.ReadFile(filepath.Join(dir, daytona.DataDirectory, name))
		if string(raw) != "{broken" {
			t.Fatalf("%s was rewritten: %q", name, raw)
		}
	}
}

// The connection round-trips with its key and is private to the server.
func TestConnectionRoundTrip(t *testing.T) {
	dir := t.TempDir()
	store, _ := storage.New(dir)
	ctx := context.Background()
	if _, ok, err := store.Connection(ctx); ok || err != nil {
		t.Fatalf("empty store: %v %v", ok, err)
	}
	want := daytona.Connection{APIURL: "https://x", APIKey: "a-long-enough-key", ProjectID: "p", CheckedAt: 5}
	evidence.secret("a-long-enough-key")
	if err := store.SaveConnection(ctx, want); err != nil {
		t.Fatal(err)
	}
	got, ok, err := store.Connection(ctx)
	if err != nil || !ok || got != want {
		t.Fatalf("got %+v %v %v", got, ok, err)
	}
	stat, _ := os.Stat(filepath.Join(dir, daytona.DataDirectory, daytona.ConnectionFile))
	if stat.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v", stat.Mode().Perm())
	}
	for i := 0; i < 2; i++ {
		if err := store.DeleteConnection(ctx); err != nil {
			t.Fatalf("delete %d: %v", i, err)
		}
	}
	if _, ok, _ := store.Connection(ctx); ok {
		t.Fatal("the connection survived its deletion")
	}
}
