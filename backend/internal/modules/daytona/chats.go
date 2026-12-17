package daytona

// ChatOptions reports the current project's execution choices.
type ChatOptions struct {
	Available           bool           `json:"available"`
	Reason              string         `json:"reason,omitempty"`
	Providers           []ChatProvider `json:"providers"`
	Repository          Repository     `json:"repository"`
	SendsProjectSecrets bool           `json:"sendsProjectSecrets"`
}

// ChatProvider reports whether a harness has a usable shared key.
type ChatProvider struct {
	ID        string `json:"id"`
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
}

// AgentSetup describes the immutable source and pinned CLI for a turn.
type AgentSetup struct {
	Origin, Branch, Commit, Provider, SessionID, Version string
	Progress                                             func(string)
}

// AgentTarget holds the short-lived SSH grant and pinned gateway identity.
type AgentTarget struct {
	Host, Home, Workspace string
	Port                  int
	User                  Secret
	HostKey               string
	SendSecrets           bool
}
