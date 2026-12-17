// Package service is the Daytona module's business logic: who may do what
// with Daytona sandboxes, the limits on them, the ledger that records who
// owns each one, and the work of keeping that ledger true to Daytona.
//
// The module's constants and errors are in the daytona package one folder up.
// Code outside the module imports this package as daytonaservice.
package service

import (
	"context"
	"errors"
	"strings"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona/storage"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
)

// Service owns the rules for Daytona sandboxes. It decides everything:
// handlers only say who is calling. It authorizes each call, hands the work
// to the part that knows it, and records the outcome.
type Service struct {
	chatSources ChatSources
	store       Store
	remote      Remote
	access      access
	audit       auditor
	connections *connections
	modelKeys   *modelKeys
	hostKeys    *hostKeys
	creator     creator
	reconciler  *reconciler
	sandboxes   sandboxes
	lifecycle   lifecycle
}

// Store persists the connection and the installation's state.
// storage.Store implements it.
type Store interface {
	Connection(ctx context.Context) (daytona.Connection, bool, error)
	SaveConnection(ctx context.Context, conn daytona.Connection) error
	DeleteConnection(ctx context.Context) error
	State(ctx context.Context) (daytona.State, error)
	UpdateState(ctx context.Context, change func(*daytona.State) error) error
}

// Remote is Daytona's API. Every call is given the connection to use, and
// returns only the module's types and sentinel errors. The Daytona
// integration implements it.
type Remote interface {
	CurrentKey(ctx context.Context, conn daytona.Connection) (daytona.KeyInfo, error)
	Budget(ctx context.Context, conn daytona.Connection) (daytona.Budget, error)
	Images(ctx context.Context, conn daytona.Connection) ([]daytona.Image, error)
	Image(ctx context.Context, conn daytona.Connection, ref string) (daytona.Image, error)
	Create(ctx context.Context, conn daytona.Connection, req daytona.RemoteCreate) (daytona.RemoteSandbox, error)
	Get(ctx context.Context, conn daytona.Connection, id string) (daytona.RemoteSandbox, error)
	Search(ctx context.Context, conn daytona.Connection, query daytona.RemoteSearch) (daytona.RemoteSandboxes, error)
	Start(ctx context.Context, conn daytona.Connection, id string) error
	Stop(ctx context.Context, conn daytona.Connection, id string) error
	Pause(ctx context.Context, conn daytona.Connection, id string) error
	Resume(ctx context.Context, conn daytona.Connection, id string) error
	Delete(ctx context.Context, conn daytona.Connection, id string) error
	SetSecret(ctx context.Context, conn daytona.Connection, secret daytona.RemoteSecret) error
	DeleteSecret(ctx context.Context, conn daytona.Connection, name string) error
	SecretDescription(ctx context.Context, conn daytona.Connection, name string) (description string, found bool, err error)
	SandboxSecrets(ctx context.Context, conn daytona.Connection, id string) (daytona.SandboxSecrets, error)
	SetSandboxSecrets(ctx context.Context, conn daytona.Connection, id string, attachments []daytona.SecretAttachment, etag string) error
	SSHGateway(ctx context.Context, conn daytona.Connection) (host string, port int, err error)
}

// HostKeyReader reads the public SSH host key a server presents, as "type
// base64", without logging in. The key of type prefer is asked for first when
// prefer is not empty. The sshgateway integration implements it.
type HostKeyReader interface {
	HostKey(ctx context.Context, host, port, prefer string) (string, error)
}

// Authorizer is the only authorization capability the service needs.
type Authorizer interface {
	Require(ctx context.Context, check coreaccess.Check) error
}

// Registrations says when a user was registered. A user who was removed and
// invited again has a later time, so does not inherit the old sandboxes. The
// user service implements it.
type Registrations interface {
	Registration(ctx context.Context, email string) (int64, bool, error)
}

// Projects says whether a project exists, without an authorization check of
// its own. The project service implements it.
type Projects interface {
	Get(ctx context.Context, id project.ID) (project.Meta, error)
}

// Option configures a Service.
type Option func(*options)

// options are what Options set, before the service is built from them.
type options struct {
	authorizer Authorizer
	recorder   coreaudit.Recorder
	now        func() time.Time
	hostKeys   HostKeyReader
}

var _ Store = (*storage.Store)(nil)

// WithAuthorizer supplies the authorizer that guards every operation. Without
// one the service fails closed: only the system actor may call it.
func WithAuthorizer(authorizer Authorizer) Option {
	return func(o *options) {
		if authorizer != nil {
			o.authorizer = authorizer
		}
	}
}

// WithAudit supplies the audit log.
func WithAudit(recorder coreaudit.Recorder) Option {
	return func(o *options) { o.recorder = coreaudit.RecorderOrNop(recorder) }
}

// WithHostKeyReader supplies the reader of SSH host keys. Without one no host
// key can be read, and none can be confirmed.
func WithHostKeyReader(reader HostKeyReader) Option {
	return func(o *options) { o.hostKeys = reader }
}

// WithClock replaces the clock, for tests.
func WithClock(now func() time.Time) Option {
	return func(o *options) {
		if now != nil {
			o.now = now
		}
	}
}

// Open returns a Service over the module's files in dataDir. The wiring calls
// it; tests use New.
func Open(dataDir string, remote Remote, registrations Registrations, projects Projects, opts ...Option) (*Service, error) {
	store, err := storage.New(dataDir)
	if err != nil {
		return nil, err
	}
	service := New(store, remote, registrations, projects, opts...)
	// Creating the state now gives the installation its identity at startup.
	if _, err := store.State(context.Background()); err != nil {
		return nil, err
	}
	return service, nil
}

// New returns a Service over store.
func New(store Store, remote Remote, registrations Registrations, projects Projects, opts ...Option) *Service {
	settings := options{authorizer: coreaccess.SystemOnlyAuthorizer{}, recorder: coreaudit.Nop{}, now: time.Now}
	for _, option := range opts {
		option(&settings)
	}
	permissions := access{authorizer: settings.authorizer, registrations: registrations}
	records := ledger{store: store, now: settings.now}
	running := newFlights()
	reconcile := newReconciler(store, remote, running, settings.now)
	saved := &connections{store: store, remote: remote, now: settings.now}
	return &Service{
		store:       store,
		remote:      remote,
		access:      permissions,
		audit:       auditor{recorder: settings.recorder},
		connections: saved,
		modelKeys:   &modelKeys{store: store, remote: remote, connections: saved, now: settings.now},
		hostKeys:    &hostKeys{store: store, remote: remote, reader: settings.hostKeys, now: settings.now},
		creator: creator{
			store: store, remote: remote, projects: projects, access: permissions,
			ledger: records, flights: running, reconciler: reconcile,
		},
		reconciler: reconcile,
		sandboxes:  sandboxes{store: store, remote: remote, access: permissions, ledger: records},
		lifecycle:  lifecycle{store: store, remote: remote, access: permissions, ledger: records},
	}
}

// Resolve is the one way to reach a sandbox by its Daytona identifier. It
// authorizes the caller for the action from the ledger alone, without calling
// Daytona, and answers ErrNotFound to a caller who may not know the sandbox
// exists. Then it reads the sandbox live. A caller who can see but not do the
// action gets ErrForbidden, and a sandbox this installation did not create
// can be seen but not changed (ErrForeign). A refusal is recorded; a plain
// read is not.
func (s *Service) Resolve(ctx context.Context, caller coreaccess.Caller, id, action string) (daytona.Sandbox, error) {
	found, err := s.lifecycle.resolve(ctx, caller, id, action)
	if err != nil && denial(err) {
		s.audit.record(ctx, caller, auditAction(action), sandboxTarget(id, ""), recordProject(found.record), err)
	}
	if err != nil {
		return daytona.Sandbox{}, err
	}
	return found.sandbox, nil
}

// authorize checks that the caller is who the context says and holds one of
// the platform permissions, and records a denial under action.
func (s *Service) authorize(ctx context.Context, caller coreaccess.Caller, action string, target coreaudit.Target, keys ...string) error {
	_, err := s.access.identify(ctx, caller)
	if err == nil {
		err = s.access.require(ctx, keys...)
	}
	if err != nil && errors.Is(err, daytona.ErrForbidden) {
		s.audit.record(ctx, caller, action, target, "", err)
	}
	return err
}

// Connection describes the saved connection, without its key.
func (s *Service) Connection(ctx context.Context, caller coreaccess.Caller) (daytona.ConnectionInfo, error) {
	if err := s.authorize(ctx, caller, coreaudit.ActionDaytonaConnectionView, connectionTarget(), daytona.PermissionConnectionManage); err != nil {
		return daytona.ConnectionInfo{}, err
	}
	s.hostKeys.refreshIfDue(ctx)
	return s.connections.info(ctx)
}

// SaveConnection changes the connection. The key and address are checked
// against Daytona first, and nothing is saved if the check fails.
func (s *Service) SaveConnection(ctx context.Context, caller coreaccess.Caller, update daytona.ConnectionUpdate) (daytona.ConnectionInfo, error) {
	if err := s.authorize(ctx, caller, coreaudit.ActionDaytonaConnectionUpdate, connectionTarget(), daytona.PermissionConnectionManage); err != nil {
		return daytona.ConnectionInfo{}, err
	}
	info, err := s.connections.save(ctx, update)
	s.audit.record(ctx, caller, coreaudit.ActionDaytonaConnectionUpdate, connectionTarget(), "", err)
	if err == nil {
		s.hostKeys.refresh(ctx)
		if described, describeErr := s.connections.info(ctx); describeErr == nil {
			info = described
		}
	}
	return info, err
}

// DeleteConnection tries to delete the model key secrets from Daytona, then
// forgets the address and key whatever came of it. The secrets Daytona was not
// confirmed to have deleted are named in the answer, and their records stay.
// The identity, ledger, and limits stay.
func (s *Service) DeleteConnection(ctx context.Context, caller coreaccess.Caller) (daytona.Disconnection, error) {
	if err := s.authorize(ctx, caller, coreaudit.ActionDaytonaConnectionDelete, connectionTarget(), daytona.PermissionConnectionManage); err != nil {
		return daytona.Disconnection{}, err
	}
	remaining, err := s.modelKeys.disconnect(ctx)
	s.audit.record(ctx, caller, coreaudit.ActionDaytonaConnectionDelete, connectionTarget(), "", err)
	return daytona.Disconnection{RemainingSecrets: remaining}, err
}

// TestConnection checks the saved connection against Daytona. A failing
// Daytona is a result, not an error.
func (s *Service) TestConnection(ctx context.Context, caller coreaccess.Caller) (daytona.TestResult, error) {
	if err := s.authorize(ctx, caller, coreaudit.ActionDaytonaConnectionTest, connectionTarget(), daytona.PermissionConnectionManage); err != nil {
		return daytona.TestResult{}, err
	}
	result, failure := s.connections.test(ctx)
	s.audit.record(ctx, caller, coreaudit.ActionDaytonaConnectionTest, connectionTarget(), "", failure)
	s.hostKeys.refresh(ctx)
	return result, nil
}

// SetModelKey gives Daytona the key of a model provider, as a secret that
// Daytona sends only to that provider's host. Remote keeps the secret's name,
// the key's last characters, and the time, and never the key. A key already
// set is replaced.
func (s *Service) SetModelKey(ctx context.Context, caller coreaccess.Caller, provider string, update daytona.ModelKeyUpdate) (daytona.ModelKeyInfo, error) {
	target := modelKeyTarget(provider)
	if err := s.authorize(ctx, caller, coreaudit.ActionDaytonaModelKeyUpdate, target, daytona.PermissionConnectionManage); err != nil {
		return daytona.ModelKeyInfo{}, err
	}
	info, err := s.modelKeys.set(ctx, provider, update)
	s.audit.record(ctx, caller, coreaudit.ActionDaytonaModelKeyUpdate, target, "", err)
	return info, err
}

// DeleteModelKey deletes a provider's secret from Daytona and forgets it. It
// asks Daytona even when Remote has no record, and forgets the record only
// once Daytona has deleted the secret or says it is already gone.
func (s *Service) DeleteModelKey(ctx context.Context, caller coreaccess.Caller, provider string) error {
	target := modelKeyTarget(provider)
	if err := s.authorize(ctx, caller, coreaudit.ActionDaytonaModelKeyDelete, target, daytona.PermissionConnectionManage); err != nil {
		return err
	}
	err := s.modelKeys.remove(ctx, provider)
	s.audit.record(ctx, caller, coreaudit.ActionDaytonaModelKeyDelete, target, "", err)
	return err
}

// ConfirmHostKey confirms the SSH host key of a gateway Daytona named. The
// key is read from the gateway again, and is confirmed only when its
// fingerprint is the one the caller was shown.
func (s *Service) ConfirmHostKey(ctx context.Context, caller coreaccess.Caller, request daytona.HostKeyConfirmation) (daytona.HostKeyInfo, error) {
	target := hostKeyTarget(request.Host, request.Port)
	if err := s.authorize(ctx, caller, coreaudit.ActionDaytonaSSHHostKeyConfirm, target, daytona.PermissionConnectionManage); err != nil {
		return daytona.HostKeyInfo{}, err
	}
	info, err := s.hostKeys.confirm(ctx, request)
	s.audit.record(ctx, caller, coreaudit.ActionDaytonaSSHHostKeyConfirm, target, "", err)
	return info, err
}

// Status reports whether sandboxes are available and what the caller may do.
// Any signed-in user may ask. Daytona is asked at most once a minute, and not
// at all when there is no connection.
func (s *Service) Status(ctx context.Context, caller coreaccess.Caller) (daytona.Status, error) {
	if _, err := s.access.identify(ctx, caller); err != nil {
		return daytona.Status{}, err
	}
	status := daytona.Status{Can: s.access.can(ctx)}
	_, configured, err := s.store.Connection(ctx)
	if err != nil {
		return daytona.Status{}, err
	}
	state, err := s.store.State(ctx)
	if err != nil {
		return daytona.Status{}, err
	}
	status.Enabled = state.Limits.Enabled
	if !configured {
		return status, nil
	}
	status.Configured = true
	status.Reachable, status.Reason = s.connections.reachable(ctx)
	return status, nil
}

// Create creates a sandbox for the caller. The key makes a retry safe: the
// same key and request returns the same sandbox, and the same key with another
// request is refused. Without a key one is made up. When Daytona's answer is
// lost, ErrCreateUncertain says so and a retry with the same key settles it.
func (s *Service) Create(ctx context.Context, caller coreaccess.Caller, input daytona.CreateInput, key string) (daytona.Sandbox, error) {
	sandbox, err := s.creator.create(ctx, caller, input, key)
	s.audit.record(ctx, caller, coreaudit.ActionDaytonaSandboxCreate, sandboxTarget(sandbox.ID, strings.TrimSpace(input.Name)), strings.TrimSpace(input.ProjectID), err)
	return sandbox, err
}

// Limits returns the limits. Whoever may manage the connection or create
// sandboxes may read them.
func (s *Service) Limits(ctx context.Context, caller coreaccess.Caller) (daytona.Limits, error) {
	if err := s.authorize(ctx, caller, coreaudit.ActionDaytonaLimitsView, connectionTarget(), daytona.PermissionConnectionManage, daytona.PermissionSandboxesCreate); err != nil {
		return daytona.Limits{}, err
	}
	state, err := s.store.State(ctx)
	if err != nil {
		return daytona.Limits{}, err
	}
	return state.Limits, nil
}

// SetLimits replaces the limits as a whole. Sandboxes that already exist are
// not changed by new limits.
func (s *Service) SetLimits(ctx context.Context, caller coreaccess.Caller, limits daytona.Limits) (daytona.Limits, error) {
	if err := s.authorize(ctx, caller, coreaudit.ActionDaytonaLimitsUpdate, connectionTarget(), daytona.PermissionConnectionManage); err != nil {
		return daytona.Limits{}, err
	}
	checked, err := limits.Checked()
	if err == nil {
		err = s.store.UpdateState(ctx, func(state *daytona.State) error {
			state.Limits = checked
			return nil
		})
	}
	s.audit.record(ctx, caller, coreaudit.ActionDaytonaLimitsUpdate, connectionTarget(), "", err)
	return checked, err
}

// Images lists the images sandboxes can boot. Whoever manages images sees all
// of them; whoever may only create sandboxes sees the allowed ones.
func (s *Service) Images(ctx context.Context, caller coreaccess.Caller) ([]daytona.Image, error) {
	if err := s.authorize(ctx, caller, coreaudit.ActionDaytonaImagesList, connectionTarget(), daytona.PermissionImagesManage, daytona.PermissionSandboxesCreate); err != nil {
		return nil, err
	}
	all, err := s.access.platform(ctx, daytona.PermissionImagesManage)
	if err != nil {
		return nil, err
	}
	conn, configured, err := s.store.Connection(ctx)
	if err != nil {
		return nil, err
	}
	if !configured {
		return nil, daytona.ErrNotConfigured
	}
	images, err := s.remote.Images(ctx, conn)
	if err != nil {
		return nil, err
	}
	if all {
		return images, nil
	}
	state, err := s.store.State(ctx)
	if err != nil {
		return nil, err
	}
	allowed := []daytona.Image{}
	for _, image := range images {
		if state.Limits.AllowsImage(image.ID, image.Name) {
			allowed = append(allowed, image)
		}
	}
	return allowed, nil
}

// Usage reports Daytona's spending and how many sandboxes Remote has of its
// limit. A key that may not read spending leaves the spending out.
func (s *Service) Usage(ctx context.Context, caller coreaccess.Caller) (daytona.Usage, error) {
	if err := s.authorize(ctx, caller, coreaudit.ActionDaytonaUsageView, connectionTarget(), daytona.PermissionUsageView); err != nil {
		return daytona.Usage{}, err
	}
	conn, configured, err := s.store.Connection(ctx)
	if err != nil {
		return daytona.Usage{}, err
	}
	if !configured {
		return daytona.Usage{}, daytona.ErrNotConfigured
	}
	state, err := s.store.State(ctx)
	if err != nil {
		return daytona.Usage{}, err
	}
	usage := daytona.Usage{MaxSandboxes: state.Limits.MaxSandboxes}
	for _, record := range state.InProject(conn.ProjectID) {
		if record.DeletingAt == 0 {
			usage.Sandboxes++
		}
	}
	usage.Budget, err = s.remote.Budget(ctx, conn)
	if errors.Is(err, daytona.ErrDaytonaCredentials) {
		return usage, nil
	}
	return usage, err
}

// Run reconciles the ledger with Daytona every few minutes until ctx ends.
// It does nothing while no connection is saved.
func (s *Service) Run(ctx context.Context) {
	s.reconciler.loop(ctx, s.chatSources.Installed)
}

// Reconcile makes the ledger agree with Daytona. It binds reservations whose
// sandbox exists, drops records whose sandbox Daytona says is gone, releases
// reservations that never produced a sandbox, and adopts sandboxes of this
// installation that have no record. Nothing is decided from a search that
// failed or was cut short: a record is dropped only after Daytona itself says
// its sandbox does not exist.
func (s *Service) Reconcile(ctx context.Context) error {
	return s.reconciler.reconcile(ctx)
}

// Get returns one sandbox, read live from Daytona.
func (s *Service) Get(ctx context.Context, caller coreaccess.Caller, id string) (daytona.Sandbox, error) {
	return s.Resolve(ctx, caller, id, daytona.ActionView)
}

// Start starts a stopped sandbox. Sandboxes must be enabled.
func (s *Service) Start(ctx context.Context, caller coreaccess.Caller, id string) (daytona.Sandbox, error) {
	return s.act(ctx, caller, id, daytona.ActionStart)
}

// Stop stops a started sandbox.
func (s *Service) Stop(ctx context.Context, caller coreaccess.Caller, id string) (daytona.Sandbox, error) {
	return s.act(ctx, caller, id, daytona.ActionStop)
}

// Pause pauses a started sandbox, keeping its memory.
func (s *Service) Pause(ctx context.Context, caller coreaccess.Caller, id string) (daytona.Sandbox, error) {
	return s.act(ctx, caller, id, daytona.ActionPause)
}

// Resume resumes a paused sandbox. Sandboxes must be enabled.
func (s *Service) Resume(ctx context.Context, caller coreaccess.Caller, id string) (daytona.Sandbox, error) {
	return s.act(ctx, caller, id, daytona.ActionResume)
}

// Delete deletes a sandbox in any state but one already being removed. A
// sandbox that is already gone counts as deleted.
func (s *Service) Delete(ctx context.Context, caller coreaccess.Caller, id string) error {
	_, err := s.act(ctx, caller, id, daytona.ActionDelete)
	return err
}

// act runs one lifecycle action: it resolves and authorizes the sandbox, checks
// its state, sends the action to Daytona without waiting for it, and returns a
// fresh read. Every attempt is recorded once, whatever stopped it.
func (s *Service) act(ctx context.Context, caller coreaccess.Caller, id, action string) (daytona.Sandbox, error) {
	var result daytona.Sandbox
	found, err := s.lifecycle.resolve(ctx, caller, id, action)
	switch {
	case err == nil:
		result, err = s.lifecycle.apply(ctx, found, action)
	case action == daytona.ActionDelete && errors.Is(err, daytona.ErrNotFound) && found.record != nil && found.operate:
		// Daytona no longer has a sandbox the caller may delete, so a retry
		// after a lost answer succeeds. The record is already dropped.
		err = nil
	}
	s.audit.record(ctx, caller, auditAction(action), sandboxTarget(id, found.sandbox.Name), recordProject(found.record), err)
	return result, err
}

// List returns one page of sandboxes. Scope "mine" lists the caller's own,
// newest first, and needs no permission. Scope "all" lists every sandbox in
// the Daytona project and needs the view or manage permission. A limit of
// zero is the default page size.
func (s *Service) List(ctx context.Context, caller coreaccess.Caller, scope, cursor string, limit int) (daytona.SandboxPage, error) {
	page, err := s.sandboxes.list(ctx, caller, scope, cursor, limit)
	if errors.Is(err, daytona.ErrForbidden) {
		s.audit.record(ctx, caller, coreaudit.ActionDaytonaSandboxesList, sandboxTarget("", ""), "", err)
	}
	return page, err
}

// SetChatSources wires the project and harness catalogs before serving requests.
func (s *Service) SetChatSources(sources ChatSources) { s.chatSources = sources }

// ChatOptions lists the harnesses available to this project member.
func (s *Service) ChatOptions(ctx context.Context, caller coreaccess.Caller, id string) (daytona.ChatOptions, error) {
	return (chatPolicy{s}).ChatOptions(ctx, caller, id)
}

// AuthorizeChat returns a validated repository snapshot for a new chat.
func (s *Service) AuthorizeChat(ctx context.Context, caller coreaccess.Caller, id, provider string) (daytona.Repository, error) {
	return (chatPolicy{s}).AuthorizeChat(ctx, caller, id, provider)
}

// PrepareTurn binds a sandbox and returns the launcher a short-lived SSH grant.
func (s *Service) PrepareTurn(ctx context.Context, t Turn) (daytona.AgentTarget, error) {
	return (turnSetup{chatPolicy{s}}).PrepareTurn(ctx, t)
}
