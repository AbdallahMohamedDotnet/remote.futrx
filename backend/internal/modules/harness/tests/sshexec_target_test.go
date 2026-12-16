package tests

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/runner"
	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
)

// The remote target tests run the stand-in "remote machine" on this very
// machine, so a path means the same file on both sides: that is how they
// check what the commands really did. They prove the transport, not any
// real sandbox.

// remoteWrite writes data to dir/name, creating folders, and returns the path.
func remoteWrite(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestRemoteTargetRunsEveryTargetMethod runs each method of a Target on a
// remote machine over a real connection and checks the result against the
// files the machine really has.
func TestRemoteTargetRunsEveryTargetMethod(t *testing.T) {
	remoteServers(t, func(t *testing.T, server *remoteServer) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		root := remoteMkdir(t)
		target := harnessruntime.Target{Remote: server.open(t), Dir: root, Env: []string{"ADDED=value with spaces", "ADDED=last wins"}}
		if target.OnHost() || target.ContainerName() != "" {
			t.Fatal("a remote target is not the host and has no container")
		}

		out, err := target.Command(ctx, "sh", "-c", `pwd; printf '%s\n' "$ADDED"`).Output()
		if err != nil || string(out) != root+"\nlast wins\n" {
			t.Fatalf("Command() = %q, %v", out, err)
		}

		content := []byte("x\x00y\n\xff\xfe end, no newline")
		file := remoteWrite(t, root, "a b/data file.bin", content)
		if got, err := target.Read(ctx, file); err != nil || !bytes.Equal(got, content) {
			t.Fatalf("Read() = %q, %v", got, err)
		}
		if size, err := target.Size(ctx, file); err != nil || size != int64(len(content)) {
			t.Fatalf("Size() = %d, %v", size, err)
		}
		if _, err := target.Read(ctx, filepath.Join(root, "missing")); err == nil {
			t.Fatal("Read(missing) succeeded")
		}

		link := filepath.Join(root, "link")
		if err := os.Symlink(file, link); err != nil {
			t.Fatal(err)
		}
		if got, err := target.Resolve(ctx, link); err != nil || got != file {
			t.Fatalf("Resolve() = %q, %v; want %q", got, err, file)
		}

		sessions := filepath.Join(root, "sessions")
		var want []string
		for _, name := range []string{"one", "two words", "line\nbreak"} {
			want = append(want, remoteWrite(t, sessions, name+"/s.jsonl", []byte("{}\n")))
		}
		remoteWrite(t, sessions, "other/not-this.jsonl", nil)
		matches, err := target.Matches(ctx, sessions, "*/s.jsonl")
		slices.Sort(matches)
		slices.Sort(want)
		if err != nil || !slices.Equal(matches, want) {
			t.Fatalf("Matches() = %q, %v; want %q", matches, err, want)
		}
		if none, err := target.Matches(ctx, filepath.Join(root, "no folder"), "*"); err != nil || len(none) != 0 {
			t.Fatalf("Matches(missing root) = %q, %v", none, err)
		}

		inside := want[0]
		if got, err := target.SessionFile(ctx, sessions, inside); err != nil || got != inside {
			t.Fatalf("SessionFile() = %q, %v", got, err)
		}
		escape := filepath.Join(sessions, "one", "escape.jsonl")
		if err := os.Symlink(file, escape); err != nil {
			t.Fatal(err)
		}
		if _, err := target.SessionFile(ctx, sessions, escape); err == nil {
			t.Fatal("SessionFile followed a link out of its folder")
		}
		if _, err := target.SessionFile(ctx, sessions, sessions); err == nil {
			t.Fatal("SessionFile accepted the folder itself")
		}

		private, err := target.PrivateDir(ctx)
		if err != nil || filepath.Dir(private) != "/tmp" || !strings.HasPrefix(filepath.Base(private), "remote-handoff-") {
			t.Fatalf("PrivateDir() = %q, %v", private, err)
		}
		if info, err := os.Stat(private); err != nil || info.Mode().Perm() != 0o700 {
			t.Fatalf("the private folder is %v, %v", info, err)
		}
		if err := target.RemovePrivateDir(ctx, private); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(private); err == nil {
			t.Fatal("RemovePrivateDir left the folder")
		}

		lines := remoteWrite(t, root, "journal.jsonl", []byte("l1\nl2\nl3\n"))
		collect := func(end int64, stopAfter int) ([]string, error) {
			var got []string
			err := target.Lines(ctx, lines, end, func(line []byte) (bool, error) {
				got = append(got, string(line))
				return stopAfter > 0 && len(got) == stopAfter, nil
			})
			return got, err
		}
		if got, err := collect(-1, 0); err != nil || !slices.Equal(got, []string{"l1\n", "l2\n", "l3\n"}) {
			t.Fatalf("Lines(all) = %q, %v", got, err)
		}
		if got, err := collect(6, 0); err != nil || !slices.Equal(got, []string{"l1\n", "l2\n"}) {
			t.Fatalf("Lines(boundary) = %q, %v", got, err)
		}
		if _, err := collect(4, 0); err == nil {
			t.Fatal("Lines accepted a boundary inside a record")
		}
		if _, err := collect(100, 0); err == nil {
			t.Fatal("Lines accepted a boundary beyond the file")
		}
		if got, err := collect(-1, 1); err != nil || !slices.Equal(got, []string{"l1\n"}) {
			t.Fatalf("Lines(stop early) = %q, %v", got, err)
		}

		journal := remoteWrite(t, root, "follow-"+strings.ReplaceAll(filepath.Base(root), "/", "")+".jsonl", []byte("first\n"))
		var seen []string
		done := make(chan error, 1)
		go func() {
			done <- target.Follow(ctx, journal, 0, func(line []byte) (bool, error) {
				seen = append(seen, string(line))
				return string(line) == "second\n", nil
			})
		}()
		if !remoteWaitFor(30*time.Second, func() bool { return len(remoteProcessesWith(journal)) > 0 }) {
			t.Fatal("the remote tail never started")
		}
		appendTo, err := os.OpenFile(journal, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = appendTo.WriteString("sec")
		_ = appendTo.Sync()
		time.Sleep(200 * time.Millisecond)
		_, _ = appendTo.WriteString("ond\n")
		_ = appendTo.Close()
		select {
		case err := <-done:
			if err != nil || !slices.Equal(seen, []string{"first\n", "second\n"}) {
				t.Fatalf("Follow() = %v, saw %q", err, seen)
			}
		case <-time.After(60 * time.Second):
			t.Fatal("Follow never returned")
		}
		if !remoteWaitFor(remoteCleanup, func() bool { return len(remoteProcessesWith(journal)) == 0 }) {
			t.Fatalf("the remote tail is still running: %v", remoteProcessesWith(journal))
		}
	})
}

// TestRemoteMachineRunsEveryMachineMethod runs each method of a Machine
// whose target is a remote machine.
func TestRemoteMachineRunsEveryMachineMethod(t *testing.T) {
	remoteServers(t, func(t *testing.T, server *remoteServer) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		root := remoteMkdir(t)
		home, work := filepath.Join(root, "home"), filepath.Join(root, "work")
		for _, dir := range []string{home, work} {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		machine := runner.NewMachine(harnessruntime.Target{Remote: server.open(t), Dir: work}, "sh", home, work)
		if machine.Home() != home || machine.WorkDir() != work {
			t.Fatalf("Home, WorkDir = %q, %q", machine.Home(), machine.WorkDir())
		}

		out, err := machine.Output(ctx, "-c", `pwd; echo out; echo err >&2`)
		if err != nil || string(out) != work+"\nout\n" {
			t.Fatalf("Output() = %q, %v", out, err)
		}
		both, err := machine.CombinedOutput(ctx, "-c", `echo out; echo err >&2`)
		if err != nil || !strings.Contains(string(both), "out\n") || !strings.Contains(string(both), "err\n") {
			t.Fatalf("CombinedOutput() = %q, %v", both, err)
		}
		if _, err := machine.Output(ctx, "-c", "echo oops >&2; exit 3"); err == nil || !strings.Contains(err.Error(), "oops") {
			t.Fatalf("Output(failing) = %v; want the tail of its stderr", err)
		}

		notes := []byte("0123456789\nsecond line\n")
		remoteWrite(t, home, "notes.txt", notes)
		if got, err := machine.ReadFile(ctx, "notes.txt", 0); err != nil || !bytes.Equal(got, notes) {
			t.Fatalf("ReadFile(0) = %q, %v", got, err)
		}
		if got, err := machine.ReadFile(ctx, "notes.txt", 11); err != nil || string(got) != "second line\n" {
			t.Fatalf("ReadFile(11) = %q, %v", got, err)
		}
		if got, err := machine.ReadFile(ctx, "notes.txt", int64(len(notes))); err != nil || len(got) != 0 {
			t.Fatalf("ReadFile(end) = %q, %v", got, err)
		}
		if _, err := machine.ReadFile(ctx, "../outside", 0); err == nil {
			t.Fatal("ReadFile left the home")
		}

		remoteWrite(t, home, "logs/b.json", nil)
		remoteWrite(t, home, "logs/a.json", nil)
		remoteWrite(t, home, "logs/c.txt", nil)
		if got, err := machine.Glob(ctx, "logs/*.json"); err != nil || !slices.Equal(got, []string{"logs/a.json", "logs/b.json"}) {
			t.Fatalf("Glob() = %q, %v", got, err)
		}
		if _, err := machine.Glob(ctx, "../*"); !errors.Is(err, adapter.ErrOutsideHome) {
			t.Fatalf("Glob(outside) = %v", err)
		}

		private, cleanup, err := machine.PrivateDir(ctx)
		if err != nil {
			t.Fatal(err)
		}
		payload := make([]byte, 1<<20)
		for i := range payload {
			payload[i] = byte(i * 7)
		}
		written := filepath.Join(private, "payload.bin")
		if err := machine.WriteFile(ctx, written, payload); err != nil {
			t.Fatal(err)
		}
		if got, err := os.ReadFile(written); err != nil || !bytes.Equal(got, payload) {
			t.Fatalf("the written file differs: %v", err)
		}
		if info, err := os.Stat(written); err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("the written file is %v, %v", info, err)
		}
		if err := machine.WriteFile(ctx, filepath.Join(work, "elsewhere"), []byte("x")); !errors.Is(err, adapter.ErrOutsideHome) {
			t.Fatalf("WriteFile(outside) = %v", err)
		}
		linked := filepath.Join(private, "deeper", "link")
		if err := machine.Link(ctx, filepath.Join(home, "notes.txt"), linked); err != nil {
			t.Fatalf("Link() = %v", err)
		}
		if got, err := os.Readlink(linked); err != nil || got != filepath.Join(home, "notes.txt") {
			t.Fatalf("the link is %q, %v", got, err)
		}
		if err := machine.Link(ctx, filepath.Join(home, "notes.txt"), filepath.Join(work, "stray")); !errors.Is(err, adapter.ErrOutsideHome) {
			t.Fatalf("Link(outside) = %v", err)
		}
		cleanup()
		if _, err := os.Stat(private); err == nil {
			t.Fatal("the private folder was not removed")
		}

		if err := machine.Remove(ctx, "notes.txt"); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(home, "notes.txt")); err == nil {
			t.Fatal("Remove left the file")
		}
		if err := machine.Remove(ctx, "notes.txt"); err != nil {
			t.Fatalf("Remove(missing) = %v", err)
		}
		keep := remoteWrite(t, work, "keep.txt", []byte("keep"))
		if err := machine.Remove(ctx, keep); !errors.Is(err, adapter.ErrOutsideHome) {
			t.Fatalf("Remove(outside) = %v", err)
		}
		if _, err := os.Stat(keep); err != nil {
			t.Fatal("Remove deleted a file outside the home")
		}
	})
}

// TestRemoteMachineFetchesFromTheMachinesOwnLoopback checks Fetch on a
// remote machine: the headers reach the server without being on a command
// line, a failing status is an error, and a non-loopback address is refused.
func TestRemoteMachineFetchesFromTheMachinesOwnLoopback(t *testing.T) {
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("curl is not installed")
	}
	var received atomic.Value
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/fail" {
			http.Error(w, "nope", http.StatusTeapot)
			return
		}
		received.Store(r.Header.Get("X-Token"))
		_, _ = io.WriteString(w, "body")
	}))
	defer web.Close()
	remoteServers(t, func(t *testing.T, server *remoteServer) {
		if server.name == "openssh" {
			if _, err := os.Stat("/usr/bin/curl"); err != nil {
				t.Skip("sshd's own PATH has no curl")
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		machine := runner.NewMachine(harnessruntime.Target{Remote: server.open(t), Dir: server.host.Workspace}, "sh", server.host.UserHome, server.host.Workspace)
		got, err := machine.Fetch(ctx, web.URL+"/ok", map[string]string{"X-Token": "fetch-secret-7731"})
		if err != nil || string(got) != "body" || received.Load() != "fetch-secret-7731" {
			t.Fatalf("Fetch() = %q, %v, header %v", got, err, received.Load())
		}
		if _, err := machine.Fetch(ctx, web.URL+"/fail", nil); err == nil {
			t.Fatal("Fetch accepted a failing status")
		}
		if _, err := machine.Fetch(ctx, "http://example.com/", nil); !errors.Is(err, adapter.ErrFetchNotLocal) {
			t.Fatalf("Fetch(non-loopback) = %v", err)
		}
	})
}

// remoteFailingRunner is a RemoteRunner that always fails to build a command.
type remoteFailingRunner struct{ calls atomic.Int64 }

// Command counts the call and returns a command that cannot start.
func (r *remoteFailingRunner) Command(ctx context.Context, _ harnessruntime.RemoteCommandSpec) *exec.Cmd {
	r.calls.Add(1)
	return harnessruntime.FailedCommand(ctx, errors.New("no machine"))
}

// remoteNilRunner is a RemoteRunner that builds nothing.
type remoteNilRunner struct{}

// Command returns no command.
func (remoteNilRunner) Command(context.Context, harnessruntime.RemoteCommandSpec) *exec.Cmd {
	return nil
}

// TestRemoteTargetFailsClosed checks that a target whose runner always
// fails, or builds nothing, or that names a container as well, errors in
// every method, and never falls back to this server: a file with the same
// path is neither read nor changed, and a binary of the same name is not
// run.
func TestRemoteTargetFailsClosed(t *testing.T) {
	dir := remoteMkdir(t)
	canary := remoteWrite(t, dir, "canary.txt", []byte("canary\n"))
	journal := remoteWrite(t, dir, "journal.jsonl", []byte("l1\nl2\n"))
	ran := filepath.Join(dir, "binary-ran")
	binary := remoteWrite(t, dir, "canary-bin", []byte("#!/bin/sh\ntouch '"+ran+"'\n"))
	if err := os.Chmod(binary, 0o755); err != nil {
		t.Fatal(err)
	}
	// A fake lxc proves the container branch is never taken either.
	bin := t.TempDir()
	remoteWrite(t, bin, "lxc", []byte("#!/bin/sh\ntouch '"+ran+"'\n"))
	if err := os.Chmod(filepath.Join(bin, "lxc"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	var requests atomic.Int64
	web := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests.Add(1) }))
	defer web.Close()

	failing := &remoteFailingRunner{}
	targets := map[string]harnessruntime.Target{
		"failing runner":          {Remote: failing, Dir: dir},
		"runner that builds none": {Remote: remoteNilRunner{}, Dir: dir},
		"container and remote":    {Remote: failing, Dir: dir, Container: &harnessruntime.ContainerCommandSpec{ContainerName: "c"}},
	}
	for name, target := range targets {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			expectError := func(what string, err error) {
				t.Helper()
				if err == nil {
					t.Errorf("%s succeeded", what)
				}
			}
			if cmd := target.Command(ctx, binary); cmd == nil || cmd.Err == nil {
				t.Errorf("Command() = %+v, want a command that cannot start", cmd)
			} else {
				expectError("Start", cmd.Start())
			}
			_, err := target.Read(ctx, canary)
			expectError("Read", err)
			_, err = target.Size(ctx, canary)
			expectError("Size", err)
			_, err = target.Resolve(ctx, canary)
			expectError("Resolve", err)
			_, err = target.Matches(ctx, dir, "*")
			expectError("Matches", err)
			_, err = target.SessionFile(ctx, dir, canary)
			expectError("SessionFile", err)
			_, err = target.PrivateDir(ctx)
			expectError("PrivateDir", err)
			expectError("RemovePrivateDir", target.RemovePrivateDir(ctx, dir))
			visit := func([]byte) (bool, error) { return false, nil }
			expectError("Lines", target.Lines(ctx, journal, -1, visit))
			expectError("Lines(boundary)", target.Lines(ctx, journal, 3, visit))
			expectError("Follow", target.Follow(ctx, journal, 0, visit))

			machine := runner.NewMachine(target, binary, dir, dir)
			_, err = machine.Output(ctx, "x")
			expectError("Output", err)
			_, err = machine.CombinedOutput(ctx, "x")
			expectError("CombinedOutput", err)
			protocol := &runnerPushProtocol{pushes: make(chan adapter.Output), lines: make(chan string, 8)}
			expectError("Converse", machine.Converse(ctx, protocol, "x"))
			_, err = machine.ReadFile(ctx, "canary.txt", 0)
			expectError("ReadFile", err)
			_, err = machine.ReadFile(ctx, "canary.txt", 3)
			expectError("ReadFile(offset)", err)
			_, err = machine.Glob(ctx, "*")
			expectError("Glob", err)
			_, _, err = machine.PrivateDir(ctx)
			expectError("PrivateDir (machine)", err)
			expectError("WriteFile", machine.WriteFile(ctx, canary, []byte("overwritten")))
			expectError("Link", machine.Link(ctx, canary, filepath.Join(dir, "link")))
			_, err = machine.Fetch(ctx, web.URL, nil)
			expectError("Fetch", err)
			// A machine that cannot be reached answers Remove as it does for
			// a file that is not there, so it returns no error; what matters
			// is that the host's file is left alone.
			_ = machine.Remove(ctx, "canary.txt")
		})
	}
	if got, err := os.ReadFile(canary); err != nil || string(got) != "canary\n" {
		t.Fatalf("the canary file is %q, %v", got, err)
	}
	if got, err := os.ReadFile(journal); err != nil || string(got) != "l1\nl2\n" {
		t.Fatalf("the journal is %q, %v", got, err)
	}
	if _, err := os.Stat(ran); err == nil {
		t.Fatal("a canary binary, or the container tool, ran on this server")
	}
	if _, err := os.Stat(filepath.Join(dir, "link")); err == nil {
		t.Fatal("a link was made on this server")
	}
	if requests.Load() != 0 {
		t.Fatalf("a fetch reached this server's loopback %d times", requests.Load())
	}
	entries, _ := filepath.Glob(filepath.Join(dir, "*"))
	if len(entries) != 3 {
		t.Fatalf("the folder changed: %v", entries)
	}
}
