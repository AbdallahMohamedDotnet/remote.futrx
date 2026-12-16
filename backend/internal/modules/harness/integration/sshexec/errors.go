package sshexec

import "errors"

// ErrClosed means a command was requested from a runner that is nil or
// closed.
var ErrClosed = errors.New("the remote connection is closed")

// ErrInvalidHost means the remote host's details are unusable. The message
// never includes the user name or any key.
var ErrInvalidHost = errors.New("invalid remote host")

// ErrInvalidCommand means a command's directory, binary, arguments, or
// environment cannot be sent to the remote machine.
var ErrInvalidCommand = errors.New("invalid remote command")

// ErrNoSSH means the ssh client or bash is not installed on this server.
var ErrNoSSH = errors.New("the ssh client is not installed on this server")
