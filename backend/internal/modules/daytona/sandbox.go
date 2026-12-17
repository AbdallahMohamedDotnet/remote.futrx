package daytona

import (
	"strings"
	"unicode"
)

// SandboxState is a sandbox's lifecycle state, normalized from Daytona's.
type SandboxState string

// Sandbox is a sandbox as the API reports it. Times are unix milliseconds.
type Sandbox struct {
	ChatID     string       `json:"chatId,omitempty"`
	ID         string       `json:"id"`
	Name       string       `json:"name"`
	State      SandboxState `json:"state"`
	Image      string       `json:"image"`
	CPU        float64      `json:"cpu"`
	MemoryGiB  float64      `json:"memoryGiB"`
	DiskGiB    float64      `json:"diskGiB"`
	Region     string       `json:"region"`
	OwnerEmail string       `json:"ownerEmail,omitempty"`
	ProjectID  string       `json:"projectId,omitempty"`
	CreatedAt  int64        `json:"createdAt"`
	UpdatedAt  int64        `json:"updatedAt"`
	LastError  string       `json:"lastError,omitempty"`
	// Actions are the actions the caller may take now, already filtered by
	// permission and state.
	Actions []string `json:"actions"`
	// Owned is true when the caller owns the sandbox.
	Owned bool `json:"owned"`
	// Managed is false for a sandbox this installation did not create.
	Managed bool `json:"managed"`
}

// SandboxPage is one page of sandboxes.
type SandboxPage struct {
	Sandboxes  []Sandbox `json:"sandboxes"`
	NextCursor string    `json:"nextCursor,omitempty"`
}

// RemoteSandbox is a sandbox as Daytona reports it.
type RemoteSandbox struct {
	ID        string
	Name      string
	State     SandboxState
	Image     string
	CPU       float64
	MemoryMiB int64
	DiskMiB   int64
	Region    string
	Labels    map[string]string
	CreatedAt int64
	UpdatedAt int64
	Error     string
}

// ReadableError returns text of Daytona's error that is safe to show: control
// characters removed, the key redacted, and cut to LastErrorLength characters.
func ReadableError(text string, key Secret) string {
	if secret := key.Reveal(); secret != "" {
		text = strings.ReplaceAll(text, secret, Redacted)
	}
	text = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, text)
	runes := []rune(text)
	if len(runes) > LastErrorLength {
		runes = runes[:LastErrorLength]
	}
	return string(runes)
}

// Allows lists the actions a sandbox in this state accepts: delete in every
// state but a vanishing one, and the one transition each resting state has.
func (s SandboxState) Allows() []string {
	switch s {
	case StateStarted:
		return []string{ActionStop, ActionPause, ActionDelete}
	case StateStopped:
		return []string{ActionStart, ActionDelete}
	case StatePaused:
		return []string{ActionResume, ActionDelete}
	case StateDestroying, StateDestroyed:
		return []string{}
	}
	return []string{ActionDelete}
}

// ValidName reports whether name follows Daytona's rule: 1 to 128 letters,
// digits, periods, underscores, and hyphens, not starting with a period or
// with a prefix Daytona reserves.
func ValidName(name string) bool {
	if len(name) < 1 || len(name) > MaxNameLength || name[0] == '.' {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		letter := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
		if !letter && c != '.' && c != '_' && c != '-' {
			return false
		}
	}
	for _, prefix := range []string{"sbx_", "vol_", "fn_", "img_", "snap_", "snap-", "build-", "refs", "by-digest", "prj-", "glb-"} {
		if strings.HasPrefix(name, prefix) {
			return false
		}
	}
	return true
}

// ValidID reports whether id could be a sandbox identifier: 1 to 128 visible
// ASCII characters.
func ValidID(id string) bool { return printable(id, MaxIdempotencyKeyLength) }
