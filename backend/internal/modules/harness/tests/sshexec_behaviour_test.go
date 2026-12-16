package tests

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"math/rand"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/sshexec"
)

// remoteSpec returns a command spec running sh -c script with args.
func remoteSpec(dir, script string, args ...string) harnessruntime.RemoteCommandSpec {
	return harnessruntime.RemoteCommandSpec{Dir: dir, Binary: "sh", Arguments: append([]string{"-c", script, "sh"}, args...)}
}

// TestSSHExecExitStatusAndStreams checks exit codes, separate and clean
// stdout and stderr (the server's own noise and banner never reach them),
// and the working folder.
func TestSSHExecExitStatusAndStreams(t *testing.T) {
	remoteServers(t, func(t *testing.T, server *remoteServer) {
		runner := server.open(t)
		for _, tc := range []struct {
			script string
			code   int
		}{{"exit 0", 0}, {"exit 7", 7}, {"kill -TERM $$", 143}, {"kill -KILL $$", 137}} {
			result := remoteRun(t, runner, remoteSpec("", tc.script), nil)
			if got := result.exitCode(); got != tc.code {
				t.Errorf("%q exited %d, want %d", tc.script, got, tc.code)
			}
			if len(result.stderr) != 0 {
				t.Errorf("%q left %q on stderr", tc.script, result.stderr)
			}
		}
		missing := remoteRun(t, runner, harnessruntime.RemoteCommandSpec{Binary: "no-such-binary-xyz"}, nil)
		if missing.exitCode() != 127 {
			t.Errorf("a missing binary exited %d, want 127: %v", missing.exitCode(), missing.err)
		}
		dir := remoteMkdir(t)
		result := remoteRun(t, runner, remoteSpec(dir, `echo out; echo err >&2; pwd`), nil)
		if result.err != nil || string(result.stdout) != "out\n"+dir+"\n" || string(result.stderr) != "err\n" {
			t.Fatalf("stdout %q, stderr %q, err %v", result.stdout, result.stderr, result.err)
		}
		if strings.Contains(string(result.stdout)+string(result.stderr), server.banner) && server.banner != "" {
			t.Fatal("the server's banner reached the caller")
		}
		if bad := remoteRun(t, runner, remoteSpec("/no/such/dir", "echo hi"), nil); bad.err == nil || strings.Contains(string(bad.stdout), "hi") {
			t.Fatalf("a missing directory still ran: %v %q", bad.err, bad.stdout)
		}
	})
}

// TestSSHExecCarriesArgumentsAndEnvironmentVerbatim checks that nothing a
// caller passes is read as shell syntax, and that environment names the
// scripts could use for themselves are harmless.
func TestSSHExecCarriesArgumentsAndEnvironmentVerbatim(t *testing.T) {
	values := []string{
		"plain", "with space", `it's "quoted"`, "line\nbreak", "$(echo pwned)", "`echo pwned`", `back\slash\n`, "*", "~", "--flag", "-n", "",
		"héllo ✓ 日本", "\xff\xfe invalid", "; touch /tmp/pwned-by-test;", "a\tb", "${HOME}",
	}
	remoteServers(t, func(t *testing.T, server *remoteServer) {
		runner := server.open(t)
		result := remoteRun(t, runner, remoteSpec("", `printf '%s\0' "$@"`, values...), nil)
		if result.err != nil {
			t.Fatalf("run: %v %s", result.err, result.stderr)
		}
		if got := strings.Split(strings.TrimSuffix(string(result.stdout), "\x00"), "\x00"); len(got) != len(values) {
			t.Fatalf("got %d arguments, want %d: %q", len(got), len(values), got)
		} else {
			for i := range values {
				if got[i] != values[i] {
					t.Errorf("argument %d = %q, want %q", i, got[i], values[i])
				}
			}
		}
		names := []string{"i", "items", "dir", "id", "status", "group", "line", "size", "g", "args", "FUNCNAME_X", "PATH_X"}
		var env []string
		for i, name := range names {
			env = append(env, name+"="+values[i%len(values)], name+"="+values[(i+3)%len(values)])
		}
		spec := remoteSpec("", `for n in "$@"; do eval "printf '%s\0' \"\$$n\""; done`, names...)
		spec.Env = env
		result = remoteRun(t, runner, spec, nil)
		if result.err != nil {
			t.Fatalf("env run: %v %s", result.err, result.stderr)
		}
		got := strings.Split(strings.TrimSuffix(string(result.stdout), "\x00"), "\x00")
		for i, name := range names {
			if want := values[(i+3)%len(values)]; len(got) <= i || got[i] != want {
				t.Errorf("%s = %q, want %q (the last value wins)", name, got[min(i, len(got)-1)], want)
			}
		}
	})
}

// TestSSHExecRejectsValuesItCannotCarry checks the refusals that happen
// before anything runs.
func TestSSHExecRejectsValuesItCannotCarry(t *testing.T) {
	server := remoteStartGateway(t)
	runner := server.open(t)
	for name, spec := range map[string]harnessruntime.RemoteCommandSpec{
		"nul in an argument": {Binary: "true", Arguments: []string{"a\x00b"}},
		"nul in the dir":     {Binary: "true", Dir: "/tmp\x00x"},
		"no binary":          {},
		"bad env name":       {Binary: "true", Env: []string{"A-B=1"}},
		"no equals":          {Binary: "true", Env: []string{"AB"}},
		"reserved prefix":    {Binary: "true", Env: []string{"__remote_run_id=1"}},
		"read-only variable": {Binary: "true", Env: []string{"UID=0"}},
		"shell option":       {Binary: "true", Env: []string{"SHELLOPTS=xtrace"}},
		"nul in env":         {Binary: "true", Env: []string{"A=b\x00c"}},
	} {
		if result := remoteRun(t, runner, spec, nil); result.err == nil {
			t.Errorf("%s: the command ran", name)
		}
	}
}

// TestSSHExecMovesLargeStreamsBothWays sends more than 32 MiB in and out
// at once and checks the bytes by hash, then reads a long one-way stream.
func TestSSHExecMovesLargeStreamsBothWays(t *testing.T) {
	remoteServers(t, func(t *testing.T, server *remoteServer) {
		runner := server.open(t)
		data := make([]byte, 33<<20+12345)
		rand.New(rand.NewSource(1)).Read(data)
		want := sha256.Sum256(data)
		result := remoteRun(t, runner, harnessruntime.RemoteCommandSpec{Binary: "cat"}, bytes.NewReader(data))
		if got := sha256.Sum256(result.stdout); result.err != nil || got != want || len(result.stdout) != len(data) {
			t.Fatalf("the round trip changed %d bytes into %d (%s): %v", len(data), len(result.stdout), hex.EncodeToString(got[:4]), result.err)
		}
		out := remoteRun(t, runner, remoteSpec("", `head -c 40000000 /dev/zero`), nil)
		if out.err != nil || len(out.stdout) != 40000000 {
			t.Fatalf("one-way output = %d bytes, %v", len(out.stdout), out.err)
		}
	})
}

// TestSSHExecKeepsOutputAfterStdinCloses checks that a command whose input
// ended, as Claude's does, keeps printing to the end.
func TestSSHExecKeepsOutputAfterStdinCloses(t *testing.T) {
	remoteServers(t, func(t *testing.T, server *remoteServer) {
		runner := server.open(t)
		result := remoteRun(t, runner, remoteSpec("", `cat >/dev/null; sleep 1; head -c 3000000 /dev/zero`), io.LimitReader(strings.NewReader(strings.Repeat("x", 100)), 100))
		if result.err != nil || len(result.stdout) != 3000000 {
			t.Fatalf("output after EOF = %d bytes, %v", len(result.stdout), result.err)
		}
	})
}

// TestSSHExecRunsManyCommandsAtOnce runs eight commands at once on one
// Runner and checks each answer, then closes the Runner, from several
// goroutines at once, while two commands are still running and more are
// being built. Nothing may race, hang, or panic; run it with -race.
func TestSSHExecRunsManyCommandsAtOnce(t *testing.T) {
	remoteServers(t, func(t *testing.T, server *remoteServer) {
		runner := server.open(t)
		var group sync.WaitGroup
		for i := 0; i < 8; i++ {
			group.Add(1)
			go func() {
				defer group.Done()
				want := "answer-" + strconv.Itoa(i)
				spec := remoteSpec("", `cat; printf '%s\n' "$ECHOED"`)
				spec.Env = []string{"ECHOED=" + want}
				result := remoteRun(t, runner, spec, strings.NewReader("in-"+want+"\n"))
				if result.exitCode() != 0 || string(result.stdout) != "in-"+want+"\n"+want+"\n" {
					t.Errorf("command %d: %v, %q, %q", i, result.err, result.stdout, result.stderr)
				}
			}()
		}
		group.Wait()

		before := remoteFolders()
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		spec1, n1 := remoteTree()
		spec2, n2 := remoteTree()
		live1 := remoteStartLive(t, ctx, runner, spec1)
		live2 := remoteStartLive(t, ctx, runner, spec2)
		var closing sync.WaitGroup
		for i := 0; i < 4; i++ {
			closing.Add(2)
			go func() {
				defer closing.Done()
				if err := runner.Close(); err != nil {
					t.Errorf("Close() = %v", err)
				}
			}()
			go func() {
				defer closing.Done()
				cmd := runner.Command(ctx, remoteSpec("", "echo late"))
				if cmd.Err != nil {
					if !errors.Is(cmd.Err, sshexec.ErrClosed) {
						t.Errorf("a late command has Err %v", cmd.Err)
					}
					return
				}
				// Built before the Close: it may run or fail, but must end.
				cmdCtx, stop := context.WithTimeout(ctx, 60*time.Second)
				defer stop()
				done := make(chan struct{})
				go func() { _ = cmd.Run(); close(done) }()
				select {
				case <-done:
				case <-cmdCtx.Done():
					_ = cmd.Process.Kill()
					<-done
				}
			}()
		}
		closing.Wait()
		cancel()
		for _, live := range []*remoteLive{live1, live2} {
			select {
			case <-live.done:
			case <-time.After(30 * time.Second):
				t.Fatal("a running command never ended after Close and cancel")
			}
		}
		remoteExpectGone(t, n1, before)
		remoteExpectGone(t, n2, before)
	})
}
