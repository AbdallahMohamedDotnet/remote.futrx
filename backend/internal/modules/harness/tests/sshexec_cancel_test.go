package tests

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/runner"
	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/sshexec"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
)

// remoteCleanup is how long the remote side has to stop a command after
// the connection that carried it ended: the leash's 45 second silence limit
// plus its 3 second grace, with some margin.
const remoteCleanup = 60 * time.Second

// remoteLive is a running remote command whose first output was awaited.
type remoteLive struct {
	cmd    *exec.Cmd
	reader *bufio.Reader
	stderr *remoteBuffer
	done   chan error
}

// remoteBuffer is a bytes.Buffer safe for one writer and one reader.
type remoteBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

// Write appends p.
func (b *remoteBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

// String returns what was written.
func (b *remoteBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// remoteTree returns a spec for a command that starts two grandchildren, each
// sleeping for a number of seconds that names this test's processes, prints
// "started", and then waits. The number is returned too.
func remoteTree() (harnessruntime.RemoteCommandSpec, string) {
	n := strconv.Itoa(4000000 + rand.Intn(5000000))
	script := `sh -c 'sleep ` + n + `; :' "$0" & sh -c 'sleep ` + n + `1; :' "$0" & echo started; while :; do sleep 0.2; done`
	return harnessruntime.RemoteCommandSpec{Binary: "sh", Arguments: []string{"-c", script, "mark-" + n}}, n
}

// remoteStartLive starts spec and waits for its first line, "started".
func remoteStartLive(t *testing.T, ctx context.Context, runner *sshexec.Runner, spec harnessruntime.RemoteCommandSpec) *remoteLive {
	t.Helper()
	cmd := runner.Command(ctx, spec)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	live := &remoteLive{cmd: cmd, reader: bufio.NewReader(stdout), stderr: &remoteBuffer{}, done: make(chan error, 1)}
	cmd.Stderr = live.stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("Start() = %v", err)
	}
	t.Cleanup(func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) })
	line, err := live.reader.ReadString('\n')
	if err != nil || line != "started\n" {
		t.Fatalf("first line = %q, %v; stderr %q", line, err, live.stderr.String())
	}
	go func() {
		_, _ = io.Copy(io.Discard, live.reader)
		live.done <- cmd.Wait()
	}()
	return live
}

// remoteExpectGone fails the test unless every remote process of tree n and
// every remote folder created since before is gone within remoteCleanup.
func remoteExpectGone(t *testing.T, n string, before map[string]bool) {
	t.Helper()
	if !remoteWaitFor(remoteCleanup, func() bool { return len(remoteProcessesWith(n)) == 0 }) {
		t.Fatalf("remote processes are still running: %v", remoteProcessesWith(n))
	}
	if !remoteWaitFor(10*time.Second, func() bool { return len(remoteNewFolders(before)) == 0 }) {
		t.Fatalf("remote folders are left: %v", remoteNewFolders(before))
	}
}

// remoteFolders returns the command folders the remote side keeps in /tmp.
func remoteFolders() map[string]bool {
	found := map[string]bool{}
	matches, _ := filepath.Glob("/tmp/remote-ssh-*")
	for _, m := range matches {
		found[m] = true
	}
	return found
}

// remoteNewFolders returns the folders of remoteFolders that are not in before.
func remoteNewFolders(before map[string]bool) []string {
	var added []string
	for m := range remoteFolders() {
		if !before[m] {
			added = append(added, m)
		}
	}
	return added
}

// TestSSHExecStopsTheRemoteCommandWhenTheLocalOneIsStopped checks that every
// way a caller stops a command also stops the remote command and its
// grandchildren, whatever the server does with the dropped connection.
func TestSSHExecStopsTheRemoteCommandWhenTheLocalOneIsStopped(t *testing.T) {
	modes := map[string]func(t *testing.T, live *remoteLive, cancel context.CancelFunc){
		"context cancel":  func(t *testing.T, live *remoteLive, cancel context.CancelFunc) { cancel() },
		"launcher killed": func(t *testing.T, live *remoteLive, cancel context.CancelFunc) { _ = live.cmd.Process.Kill() },
		"local group killed": func(t *testing.T, live *remoteLive, cancel context.CancelFunc) {
			_ = syscall.Kill(-live.cmd.Process.Pid, syscall.SIGKILL)
		},
		"terminate": func(t *testing.T, live *remoteLive, cancel context.CancelFunc) {
			_ = live.cmd.Process.Signal(syscall.SIGTERM)
		},
	}
	remoteServers(t, func(t *testing.T, server *remoteServer) {
		for name, stop := range modes {
			t.Run(name, func(t *testing.T) {
				runner := server.open(t)
				before := remoteFolders()
				spec, n := remoteTree()
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				live := remoteStartLive(t, ctx, runner, spec)
				if len(remoteProcessesWith(n)) < 3 {
					t.Fatalf("the remote command did not start its tree: %v", remoteProcessesWith(n))
				}
				stop(t, live, cancel)
				select {
				case <-live.done:
				case <-time.After(30 * time.Second):
					t.Fatal("the local command never ended")
				}
				remoteExpectGone(t, n, before)
			})
		}
	})
}

// TestSSHExecStopsThroughSessionAndConverse checks the two real callers: a
// Session whose context ends, and Machine.Converse whose context ends.
func TestSSHExecStopsThroughSessionAndConverse(t *testing.T) {
	remoteServers(t, func(t *testing.T, server *remoteServer) {
		r := server.open(t)
		t.Run("session", func(t *testing.T) {
			before := remoteFolders()
			n := strconv.Itoa(4000000 + rand.Intn(5000000))
			script := `read prompt; sh -c 'sleep ` + n + `; :' "$0" & echo "text:working"; wait`
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			record := runnerNewRecorder()
			cmd := r.Command(context.WithoutCancel(ctx), harnessruntime.RemoteCommandSpec{Binary: "sh", Arguments: []string{"-c", script, "mark-" + n}})
			session, err := runner.Start(ctx, cmd, runnerLineAdapter{}, adapter.Run{Message: adapter.TextMessage("hi")}, record.record)
			if err != nil {
				t.Fatal(err)
			}
			select {
			case <-record.seen:
			case <-time.After(20 * time.Second):
				t.Fatal("the remote command never answered")
			}
			cancel()
			_, _ = session.Wait()
			remoteExpectGone(t, n, before)
		})
		t.Run("converse", func(t *testing.T) {
			before := remoteFolders()
			n := strconv.Itoa(4000000 + rand.Intn(5000000))
			script := `sh -c 'sleep ` + n + `; :' "$0" & echo ready; wait`
			machine := runner.NewMachine(harnessruntime.Target{Remote: r}, "sh", "/", "/")
			protocol := &runnerPushProtocol{lines: make(chan string, 8)}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- machine.Converse(ctx, protocol, "-c", script, "mark-"+n) }()
			if line := runnerNextLine(t, protocol); line != "ready" {
				t.Fatalf("first line = %q", line)
			}
			cancel()
			select {
			case err := <-done:
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("Converse() = %v", err)
				}
			case <-time.After(30 * time.Second):
				t.Fatal("Converse kept going")
			}
			remoteExpectGone(t, n, before)
		})
	})
}

// TestSSHExecForwardsSignals checks that SIGINT and SIGTERM sent to the
// local command reach the remote one, which ends in its own way and whose
// own exit status is seen.
func TestSSHExecForwardsSignals(t *testing.T) {
	remoteServers(t, func(t *testing.T, server *remoteServer) {
		runner := server.open(t)
		for signal, want := range map[syscall.Signal]int{syscall.SIGINT: 43, syscall.SIGTERM: 42} {
			script := `trap 'echo caught-term; exit 42' TERM; trap 'echo caught-int; exit 43' INT; echo started; while :; do sleep 0.1; done`
			live := remoteStartLive(t, context.Background(), runner, harnessruntime.RemoteCommandSpec{Binary: "sh", Arguments: []string{"-c", script}})
			if err := live.cmd.Process.Signal(signal); err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-live.done:
				var exit *exec.ExitError
				if !errors.As(err, &exit) || exit.ExitCode() != want {
					t.Errorf("%v: exit %v, want %d", signal, err, want)
				}
			case <-time.After(30 * time.Second):
				t.Fatalf("%v: the command never ended", signal)
			}
		}
	})
}

// TestSSHExecSurvivesACutConnection checks that cutting the connection ends
// the local command and stops the remote one.
func TestSSHExecSurvivesACutConnection(t *testing.T) {
	remoteServers(t, func(t *testing.T, server *remoteServer) {
		runner := server.open(t)
		before := remoteFolders()
		spec, n := remoteTree()
		live := remoteStartLive(t, context.Background(), runner, spec)
		server.proxy.Cut()
		select {
		case err := <-live.done:
			if err == nil {
				t.Fatal("the command reported success after its connection was cut")
			}
		case <-time.After(30 * time.Second):
			t.Fatal("the local command never ended")
		}
		remoteExpectGone(t, n, before)
	})
}

// TestSSHExecSurvivesABlackHole checks that a connection that silently
// stops forwarding still ends: the remote command is stopped by the leash's
// silence limit, and the local command ends by itself.
func TestSSHExecSurvivesABlackHole(t *testing.T) {
	remoteServers(t, func(t *testing.T, server *remoteServer) {
		t.Parallel()
		runner := server.open(t)
		before := remoteFolders()
		spec, n := remoteTree()
		live := remoteStartLive(t, context.Background(), runner, spec)
		server.proxy.BlackHole()
		if !remoteWaitFor(remoteCleanup, func() bool { return len(remoteProcessesWith(n)) == 0 }) {
			t.Fatalf("the remote command kept running: %v", remoteProcessesWith(n))
		}
		select {
		case <-live.done:
		case <-time.After(80 * time.Second):
			t.Fatal("the local command never gave up on the silent connection")
		}
		remoteExpectGone(t, n, before)
	})
}

// TestSSHExecRefusesWhatItCannotTrust checks a wrong host key, a wrong
// login, and an unreachable port: each fails with fixed text, the command
// never runs, and no secret appears in the error or on stderr.
func TestSSHExecRefusesWhatItCannotTrust(t *testing.T) {
	remoteServers(t, func(t *testing.T, server *remoteServer) {
		marker := filepath.Join(t.TempDir(), "ran")
		spec := harnessruntime.RemoteCommandSpec{Binary: "touch", Arguments: []string{marker}}
		_, _, otherKey := remoteKeyPair(t)
		_, otherPEM, _ := remoteKeyPair(t)
		cases := map[string]struct {
			change func(host *service.RemoteHost)
			want   string
		}{
			"wrong host key": {func(h *service.RemoteHost) { h.HostKeys = []string{otherKey} }, "host key refused"},
			"wrong login": {func(h *service.RemoteHost) {
				h.User, h.PrivateKey = "wrong#token", otherPEM
			}, "login refused"},
			"nothing listening": {func(h *service.RemoteHost) { h.Port = remoteFreePort(t) }, "cannot connect"},
		}
		for name, tc := range cases {
			t.Run(name, func(t *testing.T) {
				host := server.host
				tc.change(&host)
				runner, err := sshexec.Open(host)
				if err != nil {
					t.Fatal(err)
				}
				defer runner.Close()
				result := remoteRun(t, runner, spec, nil)
				if result.exitCode() != 255 || !strings.Contains(string(result.stderr), tc.want) {
					t.Fatalf("exit %d, stderr %q, want %q", result.exitCode(), result.stderr, tc.want)
				}
				if _, err := os.Stat(marker); err == nil {
					t.Fatal("the command ran")
				}
				shown := string(result.stderr) + string(result.stdout) + result.err.Error()
				for _, secret := range append([]string{host.User, string(host.PrivateKey)}, server.secrets...) {
					if secret != "" && strings.Contains(shown, secret) {
						t.Fatalf("a secret reached the caller: %q", shown)
					}
				}
			})
		}
	})
}

// TestSSHExecKeepsSecretsOffCommandLines samples every command line on the
// machine while a command runs, and checks that no secret is on any, that
// the payload is gone from the remote side once the command started, that
// the remote folder is private, and that nothing is left once it ends.
func TestSSHExecKeepsSecretsOffCommandLines(t *testing.T) {
	remoteServers(t, func(t *testing.T, server *remoteServer) {
		before, runDirsBefore := remoteFolders(), remoteRunDirs()
		runner := server.open(t)
		const envValue = "env-value-9f3a77-must-stay-off-argv"
		spec := harnessruntime.RemoteCommandSpec{
			Env: []string{"API_TOKEN=" + envValue}, Binary: "sh",
			Arguments: []string{"-c", `echo started; while :; do sleep 0.1; done`},
		}
		secrets := append([]string{envValue}, server.secrets...)
		stopSampling := remoteSampleLocalSide(secrets)
		live := remoteStartLive(t, context.Background(), runner, spec)
		for round := 0; round < 5; round++ {
			for _, secret := range secrets {
				if pids := remoteProcessesWith(secret); len(pids) > 0 {
					t.Fatalf("%q is on the command line of %v", secret, pids)
				}
			}
			time.Sleep(100 * time.Millisecond)
		}
		folders := remoteNewFolders(before)
		if len(folders) != 1 {
			t.Fatalf("remote folders = %v", folders)
		}
		if info, err := os.Stat(folders[0]); err != nil || info.Mode().Perm() != 0o700 {
			t.Fatalf("remote folder mode: %v %v", info, err)
		}
		if left, _ := filepath.Glob(folders[0] + "/payload*"); len(left) > 0 {
			t.Fatalf("the payload is still on the remote machine: %v", left)
		}
		dirs := remoteNewRunDirs(runDirsBefore)
		if len(dirs) != 1 {
			t.Fatalf("local run folders = %v", dirs)
		}
		remoteCheckModes(t, dirs[0])
		_ = live.cmd.Process.Kill()
		<-live.done
		if hits := stopSampling(); len(hits) > 0 {
			t.Fatalf("a secret was on this server's side of the connection: %v", hits)
		}
		if err := runner.Close(); err != nil {
			t.Fatal(err)
		}
		if err := runner.Close(); err != nil {
			t.Fatalf("second Close() = %v", err)
		}
		if left := remoteNewRunDirs(runDirsBefore); len(left) > 0 {
			t.Fatalf("local files are left after Close: %v", left)
		}
		if !remoteWaitFor(remoteCleanup, func() bool { return len(remoteNewFolders(before)) == 0 }) {
			t.Fatalf("remote folders are left: %v", remoteNewFolders(before))
		}
		if cmd := runner.Command(context.Background(), harnessruntime.RemoteCommandSpec{Binary: "true"}); !errors.Is(cmd.Err, sshexec.ErrClosed) {
			t.Fatalf("Command after Close has Err %v", cmd.Err)
		}
	})
	var nilRunner *sshexec.Runner
	if cmd := nilRunner.Command(context.Background(), harnessruntime.RemoteCommandSpec{Binary: "true"}); cmd.Err == nil || nilRunner.Close() != nil {
		t.Fatal("a nil Runner must fail commands and close quietly")
	}
}

// remoteSampleLocalSide starts sampling, every few milliseconds and from
// now on, the command line and the environment of every process that is this
// server's side of a connection (a launcher or its ssh clients), and the
// files of the run folders, for any of secrets. The returned function stops
// the sampling and returns what it found. The remote side is not sampled
// here, as its processes are on this machine too.
func remoteSampleLocalSide(secrets []string) func() []string {
	stop := make(chan struct{})
	done := make(chan []string, 1)
	go func() {
		found := map[string]bool{}
		for {
			select {
			case <-stop:
				var hits []string
				for hit := range found {
					hits = append(hits, hit)
				}
				done <- hits
				return
			default:
			}
			for _, kind := range []string{"cmdline", "environ"} {
				entries, _ := filepath.Glob("/proc/[0-9]*/" + kind)
				for _, entry := range entries {
					args, err := os.ReadFile(filepath.Join(filepath.Dir(entry), "cmdline"))
					if err != nil || !remoteIsLocalSide(args) {
						continue
					}
					data, err := os.ReadFile(entry)
					if err != nil {
						continue
					}
					for _, secret := range secrets {
						if secret != "" && bytes.Contains(data, []byte(secret)) {
							found[entry+" holds "+secret[:4]+"..."] = true
						}
					}
				}
			}
			time.Sleep(3 * time.Millisecond)
		}
	}()
	return func() []string {
		close(stop)
		return <-done
	}
}

// remoteIsLocalSide reports whether the NUL-separated command line args is
// one of this server's own: a launch script, or an ssh client of a runner.
func remoteIsLocalSide(args []byte) bool {
	if bytes.Contains(args, []byte("launch.sh")) {
		return true
	}
	first, _, _ := bytes.Cut(args, []byte{0})
	return filepath.Base(string(first)) == "ssh" && bytes.Contains(args, []byte("remote-sandbox"))
}

// remoteRunDirs returns the run folders sshexec keeps on this server.
func remoteRunDirs() map[string]bool {
	found := map[string]bool{}
	matches, _ := filepath.Glob(filepath.Join(os.TempDir(), "remote-sshexec-*"))
	for _, m := range matches {
		found[m] = true
	}
	return found
}

// remoteNewRunDirs returns the run folders not in before.
func remoteNewRunDirs(before map[string]bool) []string {
	var added []string
	for m := range remoteRunDirs() {
		if !before[m] {
			added = append(added, m)
		}
	}
	return added
}

// remoteCheckModes fails the test unless dir is private to its owner, its
// files are too, and no payload file is left in a command folder.
func remoteCheckModes(t *testing.T, dir string) {
	t.Helper()
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		perm := info.Mode().Perm()
		switch {
		case info.IsDir() && perm != 0o700, !info.IsDir() && info.Mode()&os.ModeNamedPipe == 0 && perm != 0o600, info.Mode()&os.ModeNamedPipe != 0 && perm != 0o600:
			t.Errorf("%s has mode %v", path, perm)
		}
		if filepath.Base(path) == "payload" {
			t.Errorf("the payload %s is still on this server", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
