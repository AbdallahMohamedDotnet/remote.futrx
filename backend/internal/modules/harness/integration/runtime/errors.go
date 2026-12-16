package runtime

import "errors"

// ErrAmbiguousTarget means a Target names both a project container and a
// remote machine, so there is no single place to run its commands.
var ErrAmbiguousTarget = errors.New("a target cannot run in a container and on a remote machine")

// ErrNoRemoteCommand means a RemoteRunner returned no command.
var ErrNoRemoteCommand = errors.New("the remote runner built no command")
