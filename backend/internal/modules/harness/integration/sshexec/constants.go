package sshexec

import "time"

// hostAlias is the one host name the generated ssh configuration defines.
const hostAlias = "remote-sandbox"

// File names inside a runner's run folder.
const (
	configFile     = "config"
	knownHostsFile = "known_hosts"
	identityFile   = "identity"
	launchFile     = "launch.sh"
	leashFile      = "leash.sh"
	mainFile       = "main.sh"
	payloadFile    = "payload"
)

// runDirPrefix starts the name of a runner's run folder under the temporary
// folder.
const runDirPrefix = "remote-sshexec-"

// Folder and file modes: only this server's user may read a run folder.
const (
	dirMode  = 0o700
	fileMode = 0o600
)

// scriptPrefix starts every variable the remote scripts use, so no
// environment variable of a command can overwrite one.
const scriptPrefix = "__remote_run_"

// idBytes is the number of random bytes in a command's ID.
const idBytes = 16

// launcherPath is the shell that runs a command's launch script.
const launcherPath = "/bin/bash"

// launcherPATH is the command search path of every launch script, after the
// folder of the ssh client.
const launcherPATH = "/usr/local/bin:/usr/bin:/bin"

// killDelay is how long Wait lets the launcher's pipes drain after the
// process group is killed.
const killDelay = 5 * time.Second

// Limits on what a host may name.
const (
	maxUserLength     = 1024
	maxAddressLength  = 253
	maxLabelLength    = 63
	maxPayloadEntries = 1 << 16
)
