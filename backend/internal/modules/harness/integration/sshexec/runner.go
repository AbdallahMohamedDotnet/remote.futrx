// Package sshexec runs commands on a remote machine through the system ssh
// client. Every command uses two connections: the main one carries the
// command's own stdin, stdout, and stderr unframed, and a leash, whose input
// stays open for the command's life, carries the command's payload first and
// then heartbeats and signals. When the leash ends or goes silent the remote
// side stops the command, so killing the local process is enough to stop the
// remote one, whatever the server does with a dropped connection.
package sshexec

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"

	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
)

// The scripts are the whole protocol; see each file's header.
var (
	//go:embed launch.sh
	launchScript string
	//go:embed leash.sh
	leashScript string
	//go:embed main.sh
	mainScript string
)

// Runner builds commands that run on one remote machine. It owns a private
// run folder holding the ssh configuration, the pinned host keys, the
// identity, and the scripts, all readable by this server's user only. It is
// a harnessruntime.RemoteRunner and is safe for concurrent use.
type Runner struct {
	mu     sync.Mutex
	closed bool
	dir    string
	path   string
}

var _ harnessruntime.RemoteRunner = (*Runner)(nil)

// Open validates host and returns a Runner for it, creating its run folder.
// Nothing is written when validation fails, and no error names the user or
// any key.
func Open(host service.RemoteHost) (*Runner, error) {
	valid, err := validateHost(host)
	if err != nil {
		return nil, err
	}
	sshPath, err := exec.LookPath("ssh")
	if err != nil {
		return nil, ErrNoSSH
	}
	if _, err := os.Stat(launcherPath); err != nil {
		return nil, ErrNoSSH
	}
	if !safePath(os.TempDir()) {
		return nil, fmt.Errorf("%w: the temporary folder path has unusual characters", ErrInvalidHost)
	}
	dir, err := os.MkdirTemp("", runDirPrefix)
	if err != nil {
		return nil, fmt.Errorf("create the run folder: %w", err)
	}
	r := &Runner{dir: dir, path: filepath.Dir(sshPath) + ":" + launcherPATH}
	if err := r.write(valid); err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	return r, nil
}

// Command builds, but does not start, a command running spec on the remote
// machine. Starting it runs the launch script locally; killing its process
// group stops the remote command too. A nil or closed Runner, or a spec that
// cannot be sent, returns a command whose Err is set.
func (r *Runner) Command(ctx context.Context, spec harnessruntime.RemoteCommandSpec) *exec.Cmd {
	if r == nil {
		return harnessruntime.FailedCommand(ctx, ErrClosed)
	}
	payload, err := encodePayload(spec)
	if err != nil {
		return harnessruntime.FailedCommand(ctx, err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return harnessruntime.FailedCommand(ctx, ErrClosed)
	}
	id, err := newID()
	if err != nil {
		return harnessruntime.FailedCommand(ctx, err)
	}
	commandDir := filepath.Join(r.dir, id)
	if err := os.Mkdir(commandDir, dirMode); err != nil {
		return harnessruntime.FailedCommand(ctx, fmt.Errorf("create the command folder: %w", err))
	}
	if err := os.WriteFile(filepath.Join(commandDir, payloadFile), payload, fileMode); err != nil {
		return harnessruntime.FailedCommand(ctx, fmt.Errorf("write the command: %w", err))
	}
	cmd := exec.CommandContext(ctx, launcherPath, filepath.Join(r.dir, launchFile), r.dir, id)
	cmd.Dir = r.dir
	cmd.Env = []string{"PATH=" + r.path, "HOME=" + r.dir, "LC_ALL=C"}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		return cmd.Process.Kill()
	}
	cmd.WaitDelay = killDelay
	return cmd
}

// Close removes the whole run folder, including the files of commands still
// running. It is safe to call twice and from any goroutine.
func (r *Runner) Close() error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil
	}
	r.closed = true
	return os.RemoveAll(r.dir)
}

// write creates the files of the run folder for host.
func (r *Runner) write(host validHost) error {
	files := []struct {
		name    string
		content string
	}{
		{configFile, sshConfig(r.dir, host)},
		{knownHostsFile, knownHosts(host)},
		{launchFile, launchScript},
		{leashFile, leashScript},
		{mainFile, mainScript},
	}
	if host.privateKey != nil {
		files = append(files, struct {
			name    string
			content string
		}{identityFile, string(host.privateKey)})
	}
	for _, file := range files {
		if err := os.WriteFile(filepath.Join(r.dir, file.name), []byte(file.content), fileMode); err != nil {
			return fmt.Errorf("write the run folder: %w", err)
		}
	}
	return nil
}

// newID returns a random command ID of 128 bits in hex.
func newID() (string, error) {
	var b [idBytes]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("create a command ID: %w", err)
	}
	return hex.EncodeToString(b[:]), nil
}
