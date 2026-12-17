// Package daytona holds the constants, sentinel errors, and shared data types
// of the Daytona module. Every layer of the module imports it.
package daytona

import "time"

// Routes of the module's HTTP API. The sandbox routes append the sandbox's
// identifier, and the lifecycle actions, to SandboxesRoute.
const (
	StatusRoute         = "/api/daytona/status"
	ConnectionRoute     = "/api/daytona/connection"
	ConnectionTestRoute = "/api/daytona/connection/test"
	LimitsRoute         = "/api/daytona/limits"
	SandboxesRoute      = "/api/daytona/sandboxes"
	ImagesRoute         = "/api/daytona/images"
	UsageRoute          = "/api/daytona/usage"
	ModelKeysRoute      = "/api/daytona/model-keys"
	HostKeyConfirmRoute = "/api/daytona/ssh-host-keys/confirm"
)

// ProviderWildcard names the path segment that carries a model provider.
const ProviderWildcard = "provider"

// SandboxIDWildcard names the path segment that carries a sandbox identifier.
const SandboxIDWildcard = "id"

// MaxRequestBytes is the largest request body the API reads.
const MaxRequestBytes = 64 << 10

// IdempotencyKeyHeader carries the optional key that makes a create safe to retry.
const IdempotencyKeyHeader = "Idempotency-Key"

// The idempotency key a caller may send is 1 to 128 printable ASCII characters.
const (
	MinIdempotencyKeyLength = 1
	MaxIdempotencyKeyLength = 128
)

// Files in the module's data folder, DATA_DIR/daytona.
const (
	DataDirectory  = "daytona"
	ConnectionFile = "connection.json"
	StateFile      = "state.json"
)

// StateVersion is the schema version written to state.json.
const StateVersion = 1

// OwnerSaltBytes is the size of the random salt that makes owner labels opaque.
const OwnerSaltBytes = 32

// DefaultAPIURL is Daytona Cloud's API address.
const DefaultAPIURL = "https://api.daytona.com"

// An API key is 8 to 512 printable ASCII characters. Its last four are shown
// as a hint only when the key has at least KeyHintMinLength.
const (
	MinKeyLength     = 8
	MaxKeyLength     = 512
	KeyHintLength    = 4
	KeyHintMinLength = 12
)

// Redacted replaces a credential wherever one could be printed.
const Redacted = "[redacted]"

// Permissions of the module. The connection permission administers the
// Daytona account; the others grant what their names say. PermissionChatsRun is
// checked on a project.
const (
	PermissionConnectionManage = "daytona.connection.manage"
	PermissionSandboxesView    = "daytona.sandboxes.view"
	PermissionSandboxesManage  = "daytona.sandboxes.manage"
	PermissionSandboxesCreate  = "daytona.sandboxes.create"
	PermissionImagesManage     = "daytona.images.manage"
	PermissionUsageView        = "daytona.usage.view"
	PermissionChatsRun         = "daytona.chats.run"
)

// Labels Remote puts on every sandbox it creates. Only the first one is
// trusted to say that this installation may operate a sandbox.
const (
	LabelInstance = "futrx.instance"
	LabelOwner    = "futrx.owner-id"
	LabelProject  = "futrx.project"
	LabelRequest  = "futrx.request"
)

// OwnerLabelLength is how many hex characters of the owner hash a label keeps.
const OwnerLabelLength = 32

// The lifecycle states a sandbox is reported in.
const (
	StateQueued     = "queued"
	StateCreating   = "creating"
	StateStarting   = "starting"
	StateStarted    = "started"
	StatePausing    = "pausing"
	StatePaused     = "paused"
	StateStopping   = "stopping"
	StateStopped    = "stopped"
	StateDestroying = "destroying"
	StateDestroyed  = "destroyed"
	StateError      = "error"
	StateUnknown    = "unknown"
)

// The actions a caller can ask of a sandbox. ActionView is used for audit and
// authorization only; it never appears in a sandbox's list of actions.
const (
	ActionView   = "view"
	ActionStart  = "start"
	ActionStop   = "stop"
	ActionPause  = "pause"
	ActionResume = "resume"
	ActionDelete = "delete"
)

// ScopeMine lists the caller's own sandboxes; ScopeAll lists every sandbox
// in the Daytona project and needs the view or manage permission.
const (
	ScopeMine = "mine"
	ScopeAll  = "all"
)

// Page sizes of the sandbox list.
const (
	DefaultPageSize = 50
	MaxPageSize     = 100
)

// MaxImages bounds how many images one listing reads from Daytona.
const MaxImages = 500

// MaxReconcilePages bounds how many pages one reconcile pass reads.
const MaxReconcilePages = 50

// ReconcilePageSize is how many sandboxes one search page asks for.
const ReconcilePageSize = 100

// Project permissions the Daytona key needs. The spending permission and the
// three for secrets are optional: without the first, usage is unavailable;
// without the others, model keys cannot be saved or removed. Nothing else
// changes.
const (
	PermissionReadSandboxes   = "read:sandboxes"
	PermissionWriteSandboxes  = "write:sandboxes"
	PermissionDeleteSandboxes = "delete:sandboxes"
	PermissionReadImages      = "read:images"
	PermissionReadSpending    = "read:spending"
	PermissionReadSecrets     = "read:secrets"
	PermissionWriteSecrets    = "write:secrets"
	PermissionDeleteSecrets   = "delete:secrets"
)

// The model providers whose keys Remote can hand to Daytona, and the one host
// each key may be sent to.
const (
	ProviderAnthropic = "anthropic"
	ProviderOpenAI    = "openai"
	HostAnthropic     = "api.anthropic.com"
	HostOpenAI        = "api.openai.com"
)

// SecretNamePrefix starts the name of every Daytona secret Remote writes. The
// installation's identifier and the provider follow, separated by underscores.
const SecretNamePrefix = "futrx_"

// SecretDescriptionPrefix starts the description of every Daytona secret Remote
// writes. The installation's identifier follows, so a secret with that
// description is known to be this installation's own.
const SecretDescriptionPrefix = "Model API key managed by Remote installation "

// The states of an SSH host key.
const (
	HostKeyPending   = "pending"
	HostKeyChanged   = "changed"
	HostKeyConfirmed = "confirmed"
)

// Limits of the SSH gateway reader: the largest port, how long reading a
// host key or Daytona's configuration may take, and how soon after a read a
// plain look at the connection may read again.
const (
	MaxPort            = 65535
	HostKeyTimeout     = 5 * time.Second
	HostKeyRefreshWait = time.Minute
)

// ConfigPath is Daytona's public configuration, which names the SSH gateway.
const ConfigPath = "/config"

// Bounds on a sandbox's name and on what limits may allow.
const (
	MaxNameLength     = 128
	CPUStep           = 0.5
	MaxLimitCPU       = 64
	MaxLimitMemoryGiB = 1024
	MaxLimitDiskGiB   = 2048
	MaxLimitSandboxes = 1000
	MinIdleMinutes    = 1
	MaxIdleMinutes    = 1440
	MaxAllowedImages  = 100
	MaxImageRefLength = 256
	MaxAllowDomains   = 100
	MaxAllowCIDRs     = 100
	MaxDomainLength   = 253
)

// Default limits. Daytona stays off until an administrator enables it.
const (
	DefaultMaxSandboxesPerUser = 2
	DefaultMaxSandboxes        = 10
	DefaultMaxCPU              = 2
	DefaultMaxMemoryGiB        = 4
	DefaultMaxDiskGiB          = 10
	DefaultIdleMinutes         = 15
)

// SandboxLifetime is the longest lifetime Daytona accepts. A sandbox that
// reaches it is paused, so no sandbox outlives a day without a person
// resuming it.
const SandboxLifetime = 24 * time.Hour

// MiBPerGiB converts the sizes the API speaks to the sizes Daytona speaks.
const MiBPerGiB = 1024

// Timing of the status probe, of Daytona calls that must finish even when
// the browser goes away, and of the background reconcile.
const (
	StatusProbeTTL     = 60 * time.Second
	StatusProbeTimeout = 5 * time.Second
	CreateTimeout      = 90 * time.Second
	MutationTimeout    = 60 * time.Second
	ReconcileInterval  = 5 * time.Minute
	ReconcileTimeout   = 2 * time.Minute
	// ReconcileMinInterval is how soon after a pass a refused create may start
	// another, so a user at their limit cannot make Remote search Daytona
	// over and over.
	ReconcileMinInterval = 15 * time.Second
)

// A reservation that was never bound to a sandbox is released after this
// long, and a record marked as deleting is looked at again after DeleteGrace.
const (
	UnboundReleaseAge = 10 * time.Minute
	DeleteGrace       = 5 * time.Minute
)

// LastErrorLength is the most characters of a sandbox's error shown to users.
const LastErrorLength = 300

// Limits of the calls the Daytona integration makes: how long one request may
// take, and the largest response it reads.
const (
	RemoteRequestTimeout  = 30 * time.Second
	RemoteMaxResponseSize = 16 << 20
)

// ImageReady is the status of an image a sandbox can boot from.
const ImageReady = "ready"

// VerifyTimeout bounds how long saving or testing a connection waits for
// Daytona.
const VerifyTimeout = 15 * time.Second

// ChatOptionsRoute previews the choices for a new project chat.
const ChatOptionsRoute = "/api/daytona/chat-options"

// LabelChat links a sandbox to a chat for operator identification.
const LabelChat = "futrx.chat"

// StartupTimeout bounds waiting for a sandbox to finish booting.
const StartupTimeout = 3 * time.Minute

// Workspace limits bound editor payloads, terminal frames and preview grants.
const (
	WorkspaceFileBytes  = 1 << 20
	WorkspaceFrameBytes = 64 << 10
	WorkspacePreviewTTL = time.Minute
	WorkspaceList       = "daytona.sandbox.files.list"
	WorkspaceRead       = "daytona.sandbox.file.read"
	WorkspaceWrite      = "daytona.sandbox.file.write"
	WorkspaceTerminal   = "daytona.sandbox.terminal"
	WorkspacePreview    = "daytona.sandbox.preview"
)
