package tests

import (
	"bytes"
	"context"
	"crypto/sha256"
	"io"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// remoteOnlyRunDir returns the one run folder created since before.
func remoteOnlyRunDir(t *testing.T, before map[string]bool) string {
	t.Helper()
	dirs := remoteNewRunDirs(before)
	if len(dirs) != 1 {
		t.Fatalf("run folders = %v", dirs)
	}
	return dirs[0]
}

// TestSSHExecSurvivesNoiseBeforeTheCommand checks the start of a command
// against a sandbox whose shell prints without ever ending a line: 2 MB of it
// is skipped and the command runs cleanly, and endless output ends the
// command, within the start limit, with fixed text and nothing left behind.
func TestSSHExecSurvivesNoiseBeforeTheCommand(t *testing.T) {
	t.Run("two megabytes without a newline", func(t *testing.T) {
		server := remoteStartGatewayNoise(t, nil, "head -c 2000001 /dev/zero | tr '\\0' z\n")
		result := remoteRun(t, server.open(t), remoteSpec("", "echo ok; echo err >&2"), nil)
		if result.exitCode() != 0 || string(result.stdout) != "ok\n" || string(result.stderr) != "err\n" {
			t.Fatalf("run = %v, %q, %q", result.err, result.stdout, result.stderr)
		}
	})
	t.Run("endless", func(t *testing.T) {
		mark := "endless-noise-" + strconv.Itoa(rand.Intn(1<<30))
		server := remoteStartGatewayNoise(t, nil, "exec sh -c 'while :; do printf zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz; done' "+mark+"\n")
		t.Cleanup(func() {
			for _, pid := range remoteProcessesWith(mark) {
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
		})
		before := remoteFolders()
		runner := server.open(t)
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Second)
		defer cancel()
		cmd := runner.Command(ctx, remoteSpec("", "echo never"))
		var out, errOut bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &errOut
		started := time.Now()
		err := cmd.Run()
		var exit *exec.ExitError
		if !asExit(err, &exit) || exit.ExitCode() != 255 {
			t.Fatalf("Run() = %v after %v", err, time.Since(started))
		}
		if took := time.Since(started); took > 80*time.Second {
			t.Fatalf("it took %v", took)
		}
		if out.Len() != 0 || errOut.String() != "remote-run: the command did not start\n" {
			t.Fatalf("stdout %q, stderr %q", out.String(), errOut.String())
		}
		if !remoteWaitFor(remoteCleanup, func() bool { return len(remoteNewFolders(before)) == 0 }) {
			t.Fatalf("remote folders are left: %v", remoteNewFolders(before))
		}
	})
}

// asExit reports whether err is an exit error and stores it in target.
func asExit(err error, target **exec.ExitError) bool {
	exit, ok := err.(*exec.ExitError)
	*target = exit
	return ok
}

// TestSSHExecKillingTheLeashEndsBothSides kills only this runner's leash
// ssh client: the command ends on both sides, and the launcher says nothing
// but its fixed text, never a script path or line number.
func TestSSHExecKillingTheLeashEndsBothSides(t *testing.T) {
	remoteServers(t, func(t *testing.T, server *remoteServer) {
		runDirs := remoteRunDirs()
		runner := server.open(t)
		dir := remoteOnlyRunDir(t, runDirs)
		before := remoteFolders()
		spec, n := remoteTree()
		live := remoteStartLive(t, context.Background(), runner, spec)
		var killed int
		for _, pid := range remoteProcessesWith(dir + "/") {
			args, _ := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cmdline")
			if strings.HasPrefix(filepath.Base(string(bytes.SplitN(args, []byte{0}, 2)[0])), "ssh") && bytes.Contains(args, []byte("leash.log")) {
				_ = syscall.Kill(pid, syscall.SIGKILL)
				killed++
			}
		}
		if killed != 1 {
			t.Fatalf("found %d leash clients of this runner", killed)
		}
		select {
		case <-live.done:
		case <-time.After(40 * time.Second):
			t.Fatal("the local command never ended")
		}
		remoteExpectGone(t, n, before)
		for _, line := range strings.Split(strings.TrimSuffix(live.stderr.String(), "\n"), "\n") {
			if line != "" && !strings.HasPrefix(line, "remote-run: ") {
				t.Errorf("the launcher said %q", line)
			}
		}
		for _, bad := range []string{".sh", "line ", dir} {
			if strings.Contains(live.stderr.String(), bad) {
				t.Errorf("stderr shows %q: %q", bad, live.stderr.String())
			}
		}
	})
}

// TestSSHExecKeepsTheCommandsOwnStatusAndOutput checks that a command that
// exits 255 by itself reports 255 with no extra text, and that repeated
// SIGTERM while a slow reader drains 3 MB neither truncates the output nor
// changes the exit status of a command that ignores TERM.
func TestSSHExecKeepsTheCommandsOwnStatusAndOutput(t *testing.T) {
	remoteServers(t, func(t *testing.T, server *remoteServer) {
		runner := server.open(t)
		result := remoteRun(t, runner, remoteSpec("", "exit 255"), nil)
		if result.exitCode() != 255 || len(result.stderr) != 0 || len(result.stdout) != 0 {
			t.Fatalf("exit 255 gave %v, %q, %q", result.err, result.stdout, result.stderr)
		}

		const size = 3 << 20
		script := `trap '' TERM; echo started >&2; head -c ` + strconv.Itoa(size) + ` /dev/zero | tr '\0' a; exit 9`
		cmd := runner.Command(context.Background(), remoteSpec("", script))
		out, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		var errOut remoteBuffer
		cmd.Stderr = &errOut
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) })
		if !remoteWaitFor(30*time.Second, func() bool { return strings.Contains(errOut.String(), "started") }) {
			t.Fatal("the command never started")
		}
		stop := make(chan struct{})
		go func() {
			for {
				select {
				case <-stop:
					return
				case <-time.After(40 * time.Millisecond):
					_ = cmd.Process.Signal(syscall.SIGTERM)
				}
			}
		}()
		hash, total := sha256.New(), 0
		buf := make([]byte, 64<<10)
		for {
			n, err := out.Read(buf)
			hash.Write(buf[:n])
			total += n
			if err != nil {
				if err != io.EOF {
					t.Fatal(err)
				}
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		close(stop)
		err = cmd.Wait()
		want := sha256.Sum256(bytes.Repeat([]byte("a"), size))
		var exit *exec.ExitError
		if total != size || string(hash.Sum(nil)) != string(want[:]) {
			t.Errorf("the output has %d of %d bytes or differs", total, size)
		}
		if !asExit(err, &exit) || exit.ExitCode() != 9 {
			t.Errorf("exit = %v, want 9", err)
		}
	})
}
