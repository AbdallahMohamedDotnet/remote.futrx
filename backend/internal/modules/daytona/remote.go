package daytona

import "errors"

// RemoteCreate is a create request to Daytona.
type RemoteCreate struct {
	// Key is the idempotency key Daytona keeps the request under.
	Key         string
	Name        string
	Image       string
	CPU         float64
	MemoryGiB   int
	DiskGiB     int
	IdleMinutes int
	Labels      map[string]string
	Network     NetworkPolicy
}

// RemoteSearch selects sandboxes by label.
type RemoteSearch struct {
	Labels map[string]string
	Limit  int
	Cursor string
}

// RemoteSandboxes is one page of sandboxes from Daytona.
type RemoteSandboxes struct {
	Sandboxes  []RemoteSandbox
	NextCursor string
}

// KeyInfo describes the Daytona API key in use.
type KeyInfo struct {
	ProjectID   string
	ProjectName string
	Permissions []string
}

// Image is an image a sandbox can boot.
type Image struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Status   string `json:"status"`
	Platform bool   `json:"platform"`
	Default  bool   `json:"default"`
}

// Budget is the Daytona project's monthly spending, in cents. Times are unix
// milliseconds. A field Daytona did not report is nil.
type Budget struct {
	MonthlyLimitCents *int64 `json:"monthlyLimitCents,omitempty"`
	SpentCents        *int64 `json:"spentCents,omitempty"`
	PeriodStart       *int64 `json:"periodStart,omitempty"`
	EvaluatedAt       *int64 `json:"evaluatedAt,omitempty"`
	ExceededAt        *int64 `json:"exceededAt,omitempty"`
	StopAt            *int64 `json:"stopAt,omitempty"`
}

// Usage is Daytona's spending and how many sandboxes Remote has of the limit.
type Usage struct {
	Budget
	Sandboxes    int `json:"sandboxes"`
	MaxSandboxes int `json:"maxSandboxes"`
}

// RemoteSecret is a project secret to write to Daytona. The value is a Secret,
// so it can be printed or logged without leaking it. Daytona sends it only to
// the allowed hosts.
type RemoteSecret struct {
	Name           string
	Value          Secret
	AllowedDomains []string
	Description    string
	// CreateOnly makes Daytona refuse the write, with ErrSecretNameTaken, when
	// a secret of that name exists.
	CreateOnly bool
}

// SecretAttachment is a project secret attached to a sandbox, and the
// environment variable it is injected under. An empty Env keeps the variable
// the secret already has.
type SecretAttachment struct {
	Name string
	Env  string
}

// SandboxSecrets is what is attached to a sandbox, and the token that must
// accompany the next change to it.
type SandboxSecrets struct {
	Attachments []SecretAttachment
	ETag        string
}

// RemoteError is a failure of a Daytona call. It carries a fixed kind, one of
// the module's sentinel errors, and the code Daytona gave when that code is
// a plain identifier. It never carries Daytona's message, the address, or
// the key.
type RemoteError struct {
	Kind error
	Code string
}

// Error reports the kind and, when Daytona gave one, its code.
func (e *RemoteError) Error() string {
	if e.Code == "" {
		return e.Kind.Error()
	}
	return e.Kind.Error() + " (" + e.Code + ")"
}

// Unwrap returns the kind, so errors.Is matches the module's sentinels.
func (e *RemoteError) Unwrap() error { return e.Kind }

// Uncertain reports whether err means a request may have taken effect.
func Uncertain(err error) bool { return errors.Is(err, ErrRemoteUncertain) }

// ValidRef reports whether ref could name an image: 1 to 256 visible ASCII
// characters.
func ValidRef(ref string) bool { return printable(ref, MaxImageRefLength) }
