package runtime

import (
	"context"
	"os/exec"
)

// RemoteCommandSpec is one command to run on a remote machine. Dir is the
// working folder on that machine; Env is added to the environment the remote
// session already has, and the last value of a name wins.
type RemoteCommandSpec struct {
	Dir       string
	Env       []string
	Binary    string
	Arguments []string
}

// RemoteRunner builds commands that run on a remote machine. The command is
// a local process: killing it, or its process group, must stop the remote
// command too, and the runner arranges that. A runner that cannot build the
// command returns one whose Err is set, so starting it fails.
type RemoteRunner interface {
	Command(ctx context.Context, spec RemoteCommandSpec) *exec.Cmd
}

// FailedCommand returns a command that cannot start: starting it returns
// err. A Target uses it for a target it cannot run anything on.
func FailedCommand(ctx context.Context, err error) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "/bin/false")
	cmd.Err = err
	return cmd
}
