package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona/integration/daytonaapi"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona/integration/sshgateway"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona/storage"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/pkg/daytonatest"
)

// The people of the suite. Everyone but the stranger is registered.
const (
	admin    = "admin@example.com"
	alice    = "alice@example.com"
	bob      = "bob@example.com"
	carol    = "carol@example.com"
	viewer   = "viewer@example.com"
	manager  = "manager@example.com"
	stranger = "stranger@example.com"
	// projectA exists; projectB does not.
	projectA = "a1b2c3d4"
	projectB = "b2c3d4e5"
)

// people is the user directory: who is registered, since when, and who is an
// administrator. Removing and adding a user again gives a later time.
type people struct {
	mu         sync.Mutex
	admins     map[string]bool
	registered map[string]int64
	counter    int64
}

// add registers email, as a new registration.
func (p *people) add(email string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.counter++
	p.registered[email] = 1_000 + p.counter
}

// remove deletes the user.
func (p *people) remove(email string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.registered, email)
}

// IsAdmin implements coreaccess.IdentityDirectory.
func (p *people) IsAdmin(_ context.Context, email string) (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.admins[email], nil
}

// IsRegistered implements coreaccess.IdentityDirectory.
func (p *people) IsRegistered(_ context.Context, email string) (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	_, ok := p.registered[email]
	return ok, nil
}

// Registration implements the service's Registrations.
func (p *people) Registration(_ context.Context, email string) (int64, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	at, ok := p.registered[email]
	return at, ok, nil
}

// HasAccess implements coreaccess.ProjectMembership: nobody is a member.
func (p *people) HasAccess(context.Context, string, string) (bool, error) { return false, nil }

// projectList is the projects that exist.
type projectList map[string]bool

// Get implements the service's Projects.
func (l projectList) Get(_ context.Context, id project.ID) (project.Meta, error) {
	if !l[string(id)] {
		return project.Meta{}, project.ErrNotFound
	}
	return project.Meta{ID: id}, nil
}

// clock is a time source the tests move by hand.
type clock struct {
	mu sync.Mutex
	at time.Time
}

// now returns the current time.
func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

// advance moves the time forward.
func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = c.at.Add(d)
}

// auditLog keeps the audit entries the service records.
type auditLog struct {
	mu      sync.Mutex
	entries []coreaudit.Entry
}

// Record implements coreaudit.Recorder.
func (a *auditLog) Record(_ context.Context, entry coreaudit.Entry) {
	raw, _ := json.Marshal(entry)
	evidence.add("audit", string(raw))
	a.mu.Lock()
	defer a.mu.Unlock()
	a.entries = append(a.entries, entry)
}

// all returns the entries so far.
func (a *auditLog) all() []coreaudit.Entry {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]coreaudit.Entry(nil), a.entries...)
}

// of returns the entries of one action.
func (a *auditLog) of(action string) []coreaudit.Entry {
	var found []coreaudit.Entry
	for _, entry := range a.all() {
		if entry.Action == action {
			found = append(found, entry)
		}
	}
	return found
}

// settings choose how an env starts.
type settings struct {
	connect bool
	enable  bool
	limits  func(*daytona.Limits)
	store   func(service.Store) service.Store
	remote  func(service.Remote) service.Remote
	gateway *sshServer
}

// setting changes how an env starts.
type setting func(*settings)

// notConnected starts without a Daytona connection.
func notConnected(s *settings) { s.connect = false; s.enable = false }

// disabled connects but leaves sandboxes disabled.
func disabled(s *settings) { s.enable = false }

// withLimits changes the limits the env enables.
func withLimits(change func(*daytona.Limits)) setting {
	return func(s *settings) { s.limits = change }
}

// withScript lets a test decide what some calls to Daytona answer.
func withScript(script *scripted) setting {
	return func(s *settings) {
		s.remote = func(real service.Remote) service.Remote {
			script.Remote = real
			return script
		}
	}
}

// withGateway makes the fake Daytona name this SSH server as its gateway.
func withGateway(gateway *sshServer) setting {
	return func(s *settings) { s.gateway = gateway }
}

// withStore wraps the store the service uses.
func withStore(wrap func(service.Store) service.Store) setting {
	return func(s *settings) { s.store = wrap }
}

// env is a Remote with the Daytona module over a fake Daytona: the real
// service, storage, adapter, permission service, and HTTP handler.
type env struct {
	t       *testing.T
	fake    *daytonatest.Server
	daytona *httptest.Server
	remote  *httptest.Server
	svc     *service.Service
	store   *storage.Store
	dir     string
	clock   *clock
	audit   *auditLog
	people  *people
	perms   *coreaccess.Service
	// plain404 makes Daytona answer reads of one sandbox with a bare 404, as
	// a proxy in front of it would.
	plain404 atomic.Bool
}

// reply is an HTTP answer.
type reply struct {
	status int
	body   []byte
	header http.Header
}

// newEnv starts a fake Daytona and a Remote over it, with admin, alice, bob,
// carol, viewer, and manager registered, and alice, bob able to create.
func newEnv(t *testing.T, options ...setting) *env {
	t.Helper()
	cfg := settings{connect: true, enable: true}
	for _, option := range options {
		option(&cfg)
	}
	e := &env{t: t, dir: t.TempDir(), clock: &clock{at: time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)}, audit: &auditLog{}}
	evidence.secret(daytonatest.DefaultKey)
	fakeOptions := daytonatest.Options{Now: e.clock.now}
	if cfg.gateway != nil {
		fakeOptions.SSHHost, fakeOptions.SSHPort = gatewayHost, cfg.gateway.port()
	}
	e.fake = daytonatest.New(fakeOptions)
	e.daytona = httptest.NewServer(http.HandlerFunc(e.front))
	t.Cleanup(e.daytona.Close)

	e.people = &people{admins: map[string]bool{admin: true}, registered: map[string]int64{}}
	for _, email := range []string{admin, alice, bob, carol, viewer, manager} {
		e.people.add(email)
	}
	registry, err := coreaccess.NewRegistry(coreaccess.ManagementDefinitions())
	if err != nil {
		t.Fatal(err)
	}
	e.perms, err = coreaccess.OpenService(context.Background(), t.TempDir(), registry, e.people, e.people)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.perms.ReplaceApplicationDefinitions(daytonatest.Permissions()); err != nil {
		t.Fatal(err)
	}
	e.grant(alice, daytona.PermissionSandboxesCreate)
	e.grant(bob, daytona.PermissionSandboxesCreate)
	e.grant(viewer, daytona.PermissionSandboxesView)
	e.grant(manager, daytona.PermissionSandboxesManage)

	e.store, err = storage.New(e.dir)
	if err != nil {
		t.Fatal(err)
	}
	var store service.Store = e.store
	if cfg.store != nil {
		store = cfg.store(store)
	}
	var remote service.Remote = daytonaapi.New()
	if cfg.remote != nil {
		remote = cfg.remote(remote)
	}
	e.svc = service.New(store, remote, e.people, projectList{projectA: true},
		service.WithAuthorizer(e.perms), service.WithAudit(e.audit), service.WithClock(e.clock.now),
		service.WithHostKeyReader(sshgateway.New()))

	mux := http.NewServeMux()
	transport.New(e.svc).RegisterRoutes(mux)
	e.remote = httptest.NewServer(e.signIn(mux))
	t.Cleanup(e.remote.Close)
	t.Cleanup(func() { e.noteState() })

	if cfg.connect {
		e.connect()
	}
	if cfg.enable {
		e.setLimits(func(l *daytona.Limits) {
			l.Enabled = true
			if cfg.limits != nil {
				cfg.limits(l)
			}
		})
	}
	return e
}

// front is what answers at Daytona's address: the fake, unless plain404 says
// a proxy answers instead.
func (e *env) front(w http.ResponseWriter, r *http.Request) {
	one := strings.HasPrefix(r.URL.Path, "/sandboxes/") && !strings.HasPrefix(r.URL.Path, "/sandboxes/search")
	if e.plain404.Load() && r.Method == http.MethodGet && one {
		http.NotFound(w, r)
		return
	}
	e.fake.ServeHTTP(w, r)
}

// signIn answers as the auth middleware does: the X-User header names the
// signed-in user, and a request without it is not signed in.
func (e *env) signIn(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if email := r.Header.Get("X-User"); email != "" {
			ctx := coretransport.WithCaller(r.Context(), coreaccess.Caller{Email: email, IsAdmin: email == admin})
			ctx = coreaccess.ContextWithActor(ctx, coreaccess.UserActor(email))
			r = r.WithContext(ctx)
		}
		next.ServeHTTP(w, r)
	})
}

// ctx returns a context carrying who is calling, for calls to the service.
func (e *env) ctx(email string) context.Context {
	return coreaccess.ContextWithActor(context.Background(), coreaccess.UserActor(email))
}

// caller is the signed-in caller for email.
func (e *env) caller(email string) coreaccess.Caller {
	return coreaccess.Caller{Email: email, IsAdmin: email == admin}
}

// grant gives a user a platform permission, as an administrator would.
func (e *env) grant(email, permission string) {
	e.t.Helper()
	e.assign(email, permission, coreaccess.PlatformScope(), coreaccess.Allow)
}

// grantProject gives a user a permission on one project.
func (e *env) grantProject(email, permission, projectID string) {
	e.t.Helper()
	e.assign(email, permission, coreaccess.ProjectScope(projectID), coreaccess.Allow)
}

// denyProject forbids a user a permission on one project.
func (e *env) denyProject(email, permission, projectID string) {
	e.t.Helper()
	e.assign(email, permission, coreaccess.ProjectScope(projectID), coreaccess.Deny)
}

// assign sets one assignment.
func (e *env) assign(email, permission string, scope coreaccess.Scope, effect coreaccess.Effect) {
	e.t.Helper()
	_, err := e.perms.SetAssignment(e.ctx(admin), coreaccess.AssignmentInput{
		UserEmail: email, Permission: coreaccess.Key(permission), Effect: effect, Scope: scope,
	})
	if err != nil {
		e.t.Fatalf("assign %s to %s: %v", permission, email, err)
	}
}

// revoke removes a user's assignment of a platform permission.
func (e *env) revoke(email, permission string) {
	e.t.Helper()
	err := e.perms.RemoveAssignment(e.ctx(admin), coreaccess.AssignmentTarget{
		UserEmail: email, Permission: coreaccess.Key(permission), Scope: coreaccess.PlatformScope(),
	})
	if err != nil {
		e.t.Fatalf("revoke %s from %s: %v", permission, email, err)
	}
}

// call sends a request to Remote as user (empty for nobody signed in), with
// body encoded as JSON when it is not nil. headers are name, value pairs.
func (e *env) call(user, method, path string, body any, headers ...string) reply {
	e.t.Helper()
	var reader io.Reader
	switch value := body.(type) {
	case nil:
	case []byte:
		reader = bytes.NewReader(value)
	default:
		raw, err := json.Marshal(value)
		if err != nil {
			e.t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	request, err := http.NewRequest(method, e.remote.URL+path, reader)
	if err != nil {
		e.t.Fatal(err)
	}
	if user != "" {
		request.Header.Set("X-User", user)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		request.Header.Set(headers[i], headers[i+1])
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		e.t.Fatal(err)
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(response.Body)
	evidence.add("response", string(raw))
	return reply{status: response.StatusCode, body: raw, header: response.Header}
}

// into decodes the body as JSON.
func (r reply) into(t *testing.T, target any) {
	t.Helper()
	if err := json.Unmarshal(r.body, target); err != nil {
		t.Fatalf("body %q is not JSON: %v", r.body, err)
	}
}

// want fails unless the status is the expected one.
func (r reply) want(t *testing.T, status int) reply {
	t.Helper()
	if r.status != status {
		t.Fatalf("status = %d, want %d (body %s)", r.status, status, r.body)
	}
	return r
}

// connect saves the fake as the connection.
func (e *env) connect() {
	e.t.Helper()
	e.call(admin, http.MethodPut, daytona.ConnectionRoute, map[string]string{
		"apiUrl": e.daytona.URL, "apiKey": daytonatest.DefaultKey,
	}).want(e.t, http.StatusOK)
}

// setLimits changes the limits from what they are.
func (e *env) setLimits(change func(*daytona.Limits)) {
	e.t.Helper()
	var limits daytona.Limits
	e.call(admin, http.MethodGet, daytona.LimitsRoute, nil).want(e.t, http.StatusOK).into(e.t, &limits)
	change(&limits)
	e.call(admin, http.MethodPut, daytona.LimitsRoute, limits).want(e.t, http.StatusOK)
}

// request is a create body.
func request(name string) map[string]any {
	return map[string]any{"name": name, "cpu": 1, "memoryGiB": 1, "diskGiB": 1}
}

// create creates a sandbox as user over HTTP and returns the answer.
func (e *env) create(user, name string, headers ...string) reply {
	e.t.Helper()
	return e.call(user, http.MethodPost, daytona.SandboxesRoute, request(name), headers...)
}

// made creates a sandbox that must succeed and returns it.
func (e *env) made(user, name string) daytona.Sandbox {
	e.t.Helper()
	var sandbox daytona.Sandbox
	e.create(user, name).want(e.t, http.StatusCreated).into(e.t, &sandbox)
	return sandbox
}

// path is the route of one sandbox, with an action when given.
func path(id string, action ...string) string {
	route := daytona.SandboxesRoute + "/" + id
	for _, a := range action {
		route += "/" + a
	}
	return route
}

// state reads the ledger.
func (e *env) state() daytona.State {
	e.t.Helper()
	state, err := e.store.State(context.Background())
	if err != nil {
		e.t.Fatal(err)
	}
	return state
}

// records returns the ledger's records.
func (e *env) records() []daytona.Record { return e.state().Records }

// noteState adds the state file to the proof.
func (e *env) noteState() {
	if raw, err := os.ReadFile(filepath.Join(e.dir, daytona.DataDirectory, daytona.StateFile)); err == nil {
		evidence.add("state.json", string(raw))
	}
}

// mutations counts the requests the fake received that change something.
func (e *env) mutations() int {
	count := 0
	for _, r := range e.fake.Requests() {
		if r.Method != http.MethodGet {
			count++
		}
	}
	return count
}

// note adds an error's text to the proof and returns the error.
func note(err error) error {
	if err != nil {
		evidence.add("error", err.Error())
	}
	return err
}

// ids returns the identifiers of a page's sandboxes.
func ids(page daytona.SandboxPage) []string {
	out := []string{}
	for _, sandbox := range page.Sandboxes {
		out = append(out, sandbox.ID)
	}
	return out
}

// scripted is Daytona's API with some answers decided by a test.
type scripted struct {
	service.Remote
	mu      sync.Mutex
	creates int
	// create replaces a create. real performs it against the fake.
	create func(n int, real func() (daytona.RemoteSandbox, error)) (daytona.RemoteSandbox, error)
	// key replaces the answer to "which key is this".
	key func(real func() (daytona.KeyInfo, error)) (daytona.KeyInfo, error)
}

// Create counts the call and answers as create says.
func (s *scripted) Create(ctx context.Context, conn daytona.Connection, req daytona.RemoteCreate) (daytona.RemoteSandbox, error) {
	s.mu.Lock()
	s.creates++
	n := s.creates
	s.mu.Unlock()
	real := func() (daytona.RemoteSandbox, error) { return s.Remote.Create(ctx, conn, req) }
	if s.create == nil {
		return real()
	}
	return s.create(n, real)
}

// CurrentKey answers as key says.
func (s *scripted) CurrentKey(ctx context.Context, conn daytona.Connection) (daytona.KeyInfo, error) {
	real := func() (daytona.KeyInfo, error) { return s.Remote.CurrentKey(ctx, conn) }
	if s.key == nil {
		return real()
	}
	return s.key(real)
}

// remoteFailure is an error of the kind the adapter returns.
func remoteFailure(kind error) error { return &daytona.RemoteError{Kind: kind} }

// isForbidden reports whether err is the module's permission error.
func isForbidden(err error) bool { return errors.Is(err, daytona.ErrForbidden) }

// lastCreate returns the body of the last create Daytona received.
func lastCreate(t *testing.T, e *env) map[string]any {
	t.Helper()
	requests := e.fake.Requests()
	for i := len(requests) - 1; i >= 0; i-- {
		if requests[i].Method == http.MethodPost && requests[i].Path == "/sandboxes" {
			var body map[string]any
			if err := json.Unmarshal(requests[i].Body, &body); err != nil {
				t.Fatal(err)
			}
			return body
		}
	}
	t.Fatal("Daytona received no create")
	return nil
}

// hookStore is a store that runs a function before the next change to the
// ledger, or after the next read of the connection.
type hookStore struct {
	service.Store
	mu              sync.Mutex
	beforeUpdate    func()
	afterConnection func()
	failState       error
}

// wrap makes h stand in front of store.
func (h *hookStore) wrap(store service.Store) service.Store {
	h.Store = store
	return h
}

// UpdateState runs beforeUpdate once, then makes the change.
func (h *hookStore) UpdateState(ctx context.Context, change func(*daytona.State) error) error {
	h.mu.Lock()
	before := h.beforeUpdate
	h.beforeUpdate = nil
	h.mu.Unlock()
	if before != nil {
		before()
	}
	return h.Store.UpdateState(ctx, change)
}

// Connection reads the connection, then runs afterConnection once.
func (h *hookStore) Connection(ctx context.Context) (daytona.Connection, bool, error) {
	conn, ok, err := h.Store.Connection(ctx)
	h.mu.Lock()
	after := h.afterConnection
	h.afterConnection = nil
	h.mu.Unlock()
	if after != nil {
		after()
	}
	return conn, ok, err
}

// State fails with failState when it is set.
func (h *hookStore) State(ctx context.Context) (daytona.State, error) {
	h.mu.Lock()
	failure := h.failState
	h.mu.Unlock()
	if failure != nil {
		return daytona.State{}, failure
	}
	return h.Store.State(ctx)
}

// newServer serves handler for the rest of the test.
func newServer(t *testing.T, handler http.Handler) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server
}
