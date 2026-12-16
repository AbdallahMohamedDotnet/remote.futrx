package runtime

import "time"

// converseStderrLimit bounds the stderr a conversation keeps for its error.
const converseStderrLimit = 2048

// Time limits for removing a scratch folder, which must finish even when the
// request was cancelled. A remote command opens two connections before it
// does anything, so a remote machine gets a longer one.
const (
	removePrivateDirTimeout       = 3 * time.Second
	removeRemotePrivateDirTimeout = 15 * time.Second
)
