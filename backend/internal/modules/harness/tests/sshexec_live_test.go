package tests

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"math/rand"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/sshexec"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
)

// The live test runs the transport against a real Daytona sandbox, through
// its real SSH gateway. It is skipped unless these are set:
//
//	REMOTE_DAYTONA_API_KEY       an API key that may read the sandbox and mint an SSH token
//	REMOTE_DAYTONA_SANDBOX_ID    a started sandbox, which the test only reads and runs commands in
//	REMOTE_DAYTONA_SSH_HOST_KEY  the gateway's host key, "type base64", checked out of band
//	REMOTE_DAYTONA_API_URL       optional, default https://api.daytona.com
//
// It never creates, stops, or deletes a sandbox, and never prints the key or
// the token. The remote side is on another machine, so it is inspected with
// commands run through the transport itself.

// remoteLiveSettings are the environment variables of the live test.
const (
	liveAPIKey  = "REMOTE_DAYTONA_API_KEY"
	liveSandbox = "REMOTE_DAYTONA_SANDBOX_ID"
	liveHostKey = "REMOTE_DAYTONA_SSH_HOST_KEY"
	liveAPIURL  = "REMOTE_DAYTONA_API_URL"
)

// remoteLiveRunner returns a Runner for the live sandbox with a fresh
// 15 minute SSH token, and the token, for checks that it never leaks.
func remoteLiveRunner(t *testing.T) (*sshexec.Runner, string) {
	t.Helper()
	key, id, hostKey := os.Getenv(liveAPIKey), os.Getenv(liveSandbox), os.Getenv(liveHostKey)
	if key == "" || id == "" || hostKey == "" {
		t.Skipf("set %s, %s, and %s to run against a Daytona sandbox", liveAPIKey, liveSandbox, liveHostKey)
	}
	base := strings.TrimSuffix(os.Getenv(liveAPIURL), "/")
	if base == "" {
		base = "https://api.daytona.com"
	}
	call := func(method, path string, body io.Reader, out any) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		request, err := http.NewRequestWithContext(ctx, method, base+path, body)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+key)
		request.Header.Set("Content-Type", "application/json")
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatalf("%s %s failed", method, path)
		}
		defer response.Body.Close()
		if response.StatusCode/100 != 2 {
			t.Fatalf("%s %s answered %d", method, path, response.StatusCode)
		}
		if err := json.NewDecoder(response.Body).Decode(out); err != nil {
			t.Fatalf("%s %s: unreadable answer", method, path)
		}
	}
	var sandbox struct {
		Host string `json:"ssh_gateway_host"`
		Port int    `json:"ssh_gateway_port"`
	}
	call(http.MethodGet, "/sandboxes/"+id, nil, &sandbox)
	var token struct {
		AccessToken string `json:"access_token"`
	}
	call(http.MethodPost, "/sandboxes/"+id+"/access-token", strings.NewReader(`{"operations":["ssh"],"ports":[],"ttl_seconds":900}`), &token)
	if sandbox.Host == "" || sandbox.Port == 0 || token.AccessToken == "" {
		t.Fatal("the sandbox has no SSH gateway, or no token was issued")
	}
	host := service.RemoteHost{
		Address: sandbox.Host, Port: sandbox.Port, User: id + "#" + token.AccessToken, HostKeys: []string{hostKey},
		UserHome: "/home/daytona", Workspace: "/home/daytona",
	}
	runner, err := sshexec.Open(host)
	if err != nil {
		t.Fatalf("Open() = %v", err)
	}
	// The sandbox says where its user's home is: use it as the working folder.
	home := remoteRun(t, runner, harnessruntime.RemoteCommandSpec{Binary: "sh", Arguments: []string{"-c", `printf %s "$HOME"`}}, nil)
	if home.exitCode() == 0 && strings.HasPrefix(string(home.stdout), "/") && string(home.stdout) != host.UserHome {
		_ = runner.Close()
		host.UserHome, host.Workspace = string(home.stdout), string(home.stdout)
		if runner, err = sshexec.Open(host); err != nil {
			t.Fatalf("Open() = %v", err)
		}
	}
	t.Cleanup(func() { _ = runner.Close() })
	return runner, token.AccessToken
}

// remoteLiveCount returns how many processes of the sandbox have pattern
// in their command line, asked through the transport. The pattern's first
// letter is bracketed so the question does not count itself.
func remoteLiveCount(t *testing.T, runner *sshexec.Runner, pattern string) int {
	t.Helper()
	bracketed := "[" + pattern[:1] + "]" + pattern[1:]
	result := remoteRun(t, runner, harnessruntime.RemoteCommandSpec{Binary: "sh", Arguments: []string{"-c", `ps -eo args | grep -c "$0" || true`, bracketed}}, nil)
	count, err := strconv.Atoi(strings.TrimSpace(string(result.stdout)))
	if err != nil {
		t.Fatalf("counting processes: %v, %q, %q", result.err, result.stdout, result.stderr)
	}
	return count
}

// TestSSHExecLiveSandbox runs the shared behaviour, signal, cancel, and
// secret checks against a real sandbox.
func TestSSHExecLiveSandbox(t *testing.T) {
	runner, token := remoteLiveRunner(t)

	t.Run("exit codes and streams", func(t *testing.T) {
		for code, script := range map[int]string{0: "echo out; echo err >&2", 7: "echo out; echo err >&2; exit 7", 127: "no-such-command-here"} {
			result := remoteRun(t, runner, remoteSpec("", script), nil)
			if result.exitCode() != code {
				t.Errorf("%q: exit %d (%v), want %d; stderr %q", script, result.exitCode(), result.err, code, result.stderr)
			}
			if code != 127 && (string(result.stdout) != "out\n" || !strings.Contains(string(result.stderr), "err\n") || strings.Contains(string(result.stdout), "err")) {
				t.Errorf("%q: streams %q / %q", script, result.stdout, result.stderr)
			}
		}
	})

	t.Run("arguments and environment arrive verbatim", func(t *testing.T) {
		values := []string{"plain", "with space", "quote ' and \"", "new\nline", "$(echo no) `echo no` $HOME", `back\slash`, "*", "-leading", "", "héllo ☃"}
		spec := remoteSpec("", `for v in "$@"; do printf '[%s]' "$v"; done; printf '\n%s\n' "$LIVE_VALUE"`, values...)
		spec.Env = []string{"LIVE_VALUE=" + values[3] + values[4]}
		result := remoteRun(t, runner, spec, nil)
		var want strings.Builder
		for _, v := range values {
			want.WriteString("[" + v + "]")
		}
		want.WriteString("\n" + values[3] + values[4] + "\n")
		if result.exitCode() != 0 || string(result.stdout) != want.String() {
			t.Errorf("got %q (%v), want %q", result.stdout, result.err, want.String())
		}
	})

	t.Run("a large stream both ways", func(t *testing.T) {
		data := make([]byte, 4<<20)
		_, _ = rand.New(rand.NewSource(7)).Read(data)
		result := remoteRun(t, runner, remoteSpec("", "cat"), bytes.NewReader(data))
		if result.exitCode() != 0 || sha256.Sum256(result.stdout) != sha256.Sum256(data) {
			t.Errorf("the echoed stream differs: exit %d, %d of %d bytes", result.exitCode(), len(result.stdout), len(data))
		}
	})

	t.Run("signals are forwarded", func(t *testing.T) {
		script := `trap 'echo caught-term; exit 42' TERM; echo started; while :; do sleep 0.2; done`
		live := remoteStartLive(t, context.Background(), runner, remoteSpec("", script))
		if err := live.cmd.Process.Signal(syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		select {
		case err := <-live.done:
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 42 {
				t.Errorf("exit %v, want 42", err)
			}
		case <-time.After(60 * time.Second):
			t.Fatal("the command never ended")
		}
	})

	t.Run("cancel stops the remote tree", func(t *testing.T) {
		n := strconv.Itoa(4000000 + rand.Intn(5000000))
		script := `sh -c 'sleep ` + n + `; :' & sh -c 'sleep ` + n + `1; :' & echo started; while :; do sleep 0.2; done`
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		live := remoteStartLive(t, ctx, runner, remoteSpec("", script))
		if got := remoteLiveCount(t, runner, "sleep "+n); got < 2 {
			t.Fatalf("the remote tree has %d sleepers", got)
		}
		cancel()
		select {
		case <-live.done:
		case <-time.After(60 * time.Second):
			t.Fatal("the local command never ended")
		}
		if !remoteWaitFor(2*time.Minute, func() bool { return remoteLiveCount(t, runner, "sleep "+n) == 0 }) {
			t.Fatal("remote processes are still running after the cancel")
		}
	})

	t.Run("the token stays off command lines", func(t *testing.T) {
		stop := remoteSampleLocalSide([]string{token})
		const envValue = "live-env-value-5d1c0f-must-stay-off-argv"
		spec := remoteSpec("", `echo started; sleep 2; ps -eo args | grep -c "$1" || true`, "[l]ive-env-value")
		spec.Env = []string{"LIVE_SECRET=" + envValue}
		stopEnv := remoteSampleLocalSide([]string{envValue})
		result := remoteRun(t, runner, spec, nil)
		if hits := append(stop(), stopEnv()...); len(hits) > 0 {
			t.Errorf("a secret was on this server's side: %v", hits)
		}
		if !strings.HasSuffix(strings.TrimSpace(string(result.stdout)), "0") {
			t.Errorf("the environment value is on a sandbox command line: %q", result.stdout)
		}
	})

	t.Run("nothing is left in the sandbox's temporary folder", func(t *testing.T) {
		if !remoteWaitFor(2*time.Minute, func() bool {
			result := remoteRun(t, runner, remoteSpec("", `ls -d /tmp/remote-ssh-* 2>/dev/null | wc -l`), nil)
			return strings.TrimSpace(string(result.stdout)) == "0"
		}) {
			t.Error("command folders are left in /tmp")
		}
	})
}
