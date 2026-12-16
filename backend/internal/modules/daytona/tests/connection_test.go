package tests

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
	"github.com/futrx-com/remote.futrx.com/pkg/daytonatest"
)

// counting is a server that answers 404 to everything and counts what it
// received, standing in for a host the key must never reach.
func counting(t *testing.T) (*httptest.Server, *atomic.Int64) {
	t.Helper()
	var received atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received.Add(1)
		http.NotFound(w, r)
	}))
	t.Cleanup(server.Close)
	return server, &received
}

// connection reads what the API says about the connection.
func connection(t *testing.T, e *env) daytona.ConnectionInfo {
	t.Helper()
	var info daytona.ConnectionInfo
	e.call(admin, "GET", daytona.ConnectionRoute, nil).want(t, 200).into(t, &info)
	return info
}

// A new address without a key is refused, and the saved key is never sent to
// the new host.
func TestChangedAddressWithoutKeyIsRefused(t *testing.T) {
	e := newEnv(t)
	other, received := counting(t)
	before := connection(t, e)

	reply := e.call(admin, "PUT", daytona.ConnectionRoute, map[string]string{"apiUrl": other.URL}).want(t, 400)
	if strings.Contains(string(reply.body), daytonatest.DefaultKey) {
		t.Fatal("the response holds the key")
	}
	if received.Load() != 0 {
		t.Fatalf("the new host received %d requests", received.Load())
	}
	if after := connection(t, e); !reflect.DeepEqual(after, before) {
		t.Fatalf("the connection changed: %+v -> %+v", before, after)
	}
}

// Addresses that could leak the key or are not Daytona's are refused before
// anything is sent.
func TestUnsafeAddressesAreRefused(t *testing.T) {
	e := newEnv(t)
	before := len(e.fake.Requests())
	for _, address := range []string{
		"http://example.com", "http://10.0.0.5:8080", "ftp://example.com", "https://user:pass@example.com",
		"https://example.com?x=1", "https://example.com#frag", "https://", "not a url",
	} {
		body := map[string]string{"apiUrl": address, "apiKey": daytonatest.DefaultKey}
		e.call(admin, "PUT", daytona.ConnectionRoute, body).want(t, 400)
	}
	if len(e.fake.Requests()) != before {
		t.Fatal("the fake received requests while addresses were refused")
	}
}

// A redirect is not followed, so the key never reaches the host it points to.
func TestRedirectIsNotFollowed(t *testing.T) {
	e := newEnv(t)
	target, received := counting(t)
	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+r.URL.Path, http.StatusTemporaryRedirect)
	}))
	t.Cleanup(redirector.Close)

	body := map[string]string{"apiUrl": redirector.URL, "apiKey": daytonatest.DefaultKey}
	if got := e.call(admin, "PUT", daytona.ConnectionRoute, body); got.status < 400 {
		t.Fatalf("status = %d, want a failure", got.status)
	}
	if received.Load() != 0 {
		t.Fatalf("the redirect target received %d requests", received.Load())
	}
	if connection(t, e).APIURL != e.daytona.URL {
		t.Fatal("the connection changed")
	}
}

// DAYTONA_V2_API_URL cannot move the key to another host: the call fails
// closed and the host named there receives nothing.
func TestEnvironmentAddressReceivesNothing(t *testing.T) {
	other, received := counting(t)
	t.Setenv("DAYTONA_V2_API_URL", other.URL)
	e := newEnv(t, notConnected)

	body := map[string]string{"apiUrl": e.daytona.URL, "apiKey": daytonatest.DefaultKey}
	if got := e.call(admin, "PUT", daytona.ConnectionRoute, body); got.status < 400 {
		t.Fatalf("status = %d, want a failure", got.status)
	}
	if received.Load() != 0 {
		t.Fatalf("the host in the environment received %d requests", received.Load())
	}
	if n := len(e.fake.Requests()); n != 0 {
		t.Fatalf("the configured host received %d requests", n)
	}
}

// A key that fails verification, or lacks permissions, saves nothing and
// leaves the working connection as it was.
func TestFailedVerificationKeepsTheConnection(t *testing.T) {
	e := newEnv(t)
	before := connection(t, e)
	e.call(admin, "PUT", daytona.ConnectionRoute, map[string]string{"apiKey": "a-key-daytona-refuses"}).want(t, 502)
	if after := connection(t, e); !reflect.DeepEqual(after, before) {
		t.Fatalf("the connection changed: %+v -> %+v", before, after)
	}

	weak := daytonatest.New(daytonatest.Options{Key: "weak_key_for_tests_only", Permissions: []string{daytonatest.ReadSandboxes}})
	server := httptest.NewServer(weak)
	t.Cleanup(server.Close)
	evidence.secret("weak_key_for_tests_only")
	got := e.call(admin, "PUT", daytona.ConnectionRoute, map[string]string{"apiUrl": server.URL, "apiKey": "weak_key_for_tests_only"}).want(t, 400)
	for _, name := range []string{"write:sandboxes", "delete:sandboxes", "read:images"} {
		if !strings.Contains(string(got.body), name) {
			t.Fatalf("the refusal does not name %s: %s", name, got.body)
		}
	}
	if after := connection(t, e); !reflect.DeepEqual(after, before) {
		t.Fatalf("the connection changed: %+v -> %+v", before, after)
	}
}

// Records are kept per Daytona project, so a key Daytona reports no project
// for is refused.
func TestKeyWithoutProjectIsRefused(t *testing.T) {
	script := &scripted{key: func(func() (daytona.KeyInfo, error)) (daytona.KeyInfo, error) {
		return daytona.KeyInfo{Permissions: []string{"read:sandboxes", "write:sandboxes", "delete:sandboxes", "read:images"}}, nil
	}}
	e := newEnv(t, notConnected, withScript(script))
	body := map[string]string{"apiUrl": e.daytona.URL, "apiKey": daytonatest.DefaultKey}
	e.call(admin, "PUT", daytona.ConnectionRoute, body).want(t, 400)
	if connection(t, e).KeySet {
		t.Fatal("a connection without a project was saved")
	}
}

// What the API reports about the connection holds the end of the key, not the
// key; the files are private; and forgetting the connection keeps the
// installation's identity and ledger.
func TestConnectionReportAndFiles(t *testing.T) {
	e := newEnv(t)
	made := e.made(alice, "kept")
	info := connection(t, e)
	if !info.KeySet || info.KeyHint != "only" || info.InstanceID == "" || info.ProjectID == "" || info.CheckedAt == 0 {
		t.Fatalf("connection = %+v", info)
	}

	for name, mode := range map[string]os.FileMode{daytona.ConnectionFile: 0o600, daytona.StateFile: 0o600} {
		stat, err := os.Stat(filepath.Join(e.dir, daytona.DataDirectory, name))
		if err != nil || stat.Mode().Perm() != mode {
			t.Fatalf("%s: %v %v, want %v", name, stat, err, mode)
		}
	}
	if stat, err := os.Stat(filepath.Join(e.dir, daytona.DataDirectory)); err != nil || stat.Mode().Perm() != 0o700 {
		t.Fatalf("folder: %v %v", stat, err)
	}

	e.call(admin, "DELETE", daytona.ConnectionRoute, nil).want(t, 200)
	after := connection(t, e)
	if after.KeySet || after.APIURL != daytona.DefaultAPIURL || after.InstanceID != "" {
		t.Fatalf("after delete: %+v", after)
	}
	if state := e.state(); state.InstanceID != info.InstanceID || len(state.Records) != 1 || state.Records[0].DaytonaID != made.ID {
		t.Fatalf("state after delete: %+v", state)
	}
	if n := len(e.fake.Sandboxes()); n != 1 {
		t.Fatalf("forgetting the connection changed Daytona: %d sandboxes", n)
	}
}

// Test reports a failing Daytona as a result, and records when a good check
// last passed.
func TestConnectionTestReportsFailureAsResult(t *testing.T) {
	e := newEnv(t)
	var result daytona.TestResult
	e.call(admin, "POST", daytona.ConnectionTestRoute, nil).want(t, 200).into(t, &result)
	if !result.OK || result.ProjectID == "" || len(result.MissingPermissions) != 0 {
		t.Fatalf("result = %+v", result)
	}
	e.fake.SetPermissions(daytonatest.ReadSandboxes, daytonatest.WriteSandboxes, daytonatest.DeleteSandboxes, daytonatest.ReadImages)
	e.call(admin, "POST", daytona.ConnectionTestRoute, nil).want(t, 200).into(t, &result)
	want := []string{"read:spending", "read:secrets", "write:secrets", "delete:secrets"}
	if !result.OK || !slices.Equal(result.MissingPermissions, want) {
		t.Fatalf("result = %+v, want ok with %v missing", result, want)
	}
	e.fake.SetKey("rotated")
	e.call(admin, "POST", daytona.ConnectionTestRoute, nil).want(t, 200).into(t, &result)
	if result.OK || result.Reason == "" {
		t.Fatalf("result = %+v, want a failure with a reason", result)
	}
}

// Changes to the connection are serialised: concurrent saves and deletes
// leave either a whole connection or none.
func TestConcurrentConnectionChanges(t *testing.T) {
	e := newEnv(t)
	var group sync.WaitGroup
	for i := 0; i < 12; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			if i%3 == 0 {
				e.call(admin, "DELETE", daytona.ConnectionRoute, nil)
				return
			}
			e.call(admin, "PUT", daytona.ConnectionRoute, map[string]string{"apiUrl": e.daytona.URL, "apiKey": daytonatest.DefaultKey})
		}()
	}
	group.Wait()
	conn, ok, err := e.store.Connection(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if ok && (conn.APIURL != e.daytona.URL || conn.ProjectID == "" || conn.APIKey.Reveal() != daytonatest.DefaultKey) {
		t.Fatalf("mixed connection: %+v", conn)
	}
}

// Printing, logging, or encoding a connection never shows its key.
func TestConnectionNeverPrintsItsKey(t *testing.T) {
	conn := daytona.Connection{APIURL: "https://x", APIKey: "super-secret-key-1234"}
	evidence.secret("super-secret-key-1234")
	for _, text := range []string{
		fmtAll(conn), fmtAll(&conn), fmtAll(conn.APIKey), jsonOf(t, conn), jsonOf(t, conn.APIKey), logOf(conn),
	} {
		if strings.Contains(text, "super-secret-key-1234") {
			t.Fatalf("the key was printed: %s", text)
		}
	}
	if conn.APIKey.Reveal() != "super-secret-key-1234" {
		t.Fatal("Reveal does not return the key")
	}
}
