// Package daytonatest is an in-memory stand-in for the part of the Daytona
// API that Remote uses. It serves the contract's JSON shapes and error
// envelope, so the real SDK can run against it, and it can be made to fail in
// the ways a real service does: refusals, lost responses, stale searches,
// sandboxes that vanish.
//
// It is for tests and for the daytona-fake development program. It is not
// part of the Remote server.
package daytonatest

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// DefaultKey is the API key a Server accepts when Options names none. It is
// obviously not a real key.
const DefaultKey = "dtn_fake_key_for_tests_only"

// TraceHeader is the header every response carries.
const TraceHeader = "x-daytona-trace-id"

// Permissions the fake checks, named as Daytona names them.
const (
	ReadSandboxes   = "read:sandboxes"
	WriteSandboxes  = "write:sandboxes"
	DeleteSandboxes = "delete:sandboxes"
	ReadImages      = "read:images"
	ReadSpending    = "read:spending"
	ReadSecrets     = "read:secrets"
	WriteSecrets    = "write:secrets"
	DeleteSecrets   = "delete:secrets"
)

// Options configure a Server. The zero value is a working server.
type Options struct {
	// Key is the bearer token accepted. Default DefaultKey.
	Key string
	// Permissions the key holds. Default: all of them.
	Permissions []string
	// ProjectID and ProjectName are what the key reports.
	ProjectID   string
	ProjectName string
	// Latency is how long each step of a state change takes, as seen by
	// reads. Zero makes every change finish at once.
	Latency time.Duration
	// Now is the clock. Default time.Now. Advance moves it forward.
	Now func() time.Time
	// Images are the images the project has. Default: one default image.
	Images []Image
	// SSHHost and SSHPort are the SSH gateway GET /config names. With no
	// host the configuration names no gateway.
	SSHHost string
	SSHPort int
}

// Image is an image the fake serves.
type Image struct {
	ID      string
	Name    string
	Status  string
	Default bool
}

// Request is a request the fake received.
type Request struct {
	Method        string
	Path          string
	Query         string
	Authorization string
	Body          []byte
	Header        http.Header
}

// Server is the fake. It is an http.Handler and safe for concurrent use.
type Server struct {
	mu        sync.Mutex
	opts      Options
	key       string
	perms     map[string]bool
	images    []Image
	budget    *Budget
	offset    time.Duration
	sandboxes map[string]*sandbox
	secrets   map[string]*secret
	order     []string
	idem      map[string]idempotent
	faults    []*fault
	requests  []Request
	creates   int
	stale     bool
}

// Budget is what GET /usage/budget answers.
type Budget struct {
	MonthlyLimitCents *int64
	SpentCents        *int64
}

// New returns a Server.
func New(opts Options) *Server {
	if opts.Key == "" {
		opts.Key = DefaultKey
	}
	if opts.ProjectID == "" {
		opts.ProjectID = "6f1c7a52-3b0e-4d58-9a41-0c2d5e8b7f10"
	}
	if opts.ProjectName == "" {
		opts.ProjectName = "fake-project"
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Permissions == nil {
		opts.Permissions = []string{ReadSandboxes, WriteSandboxes, DeleteSandboxes, ReadImages, ReadSpending, ReadSecrets, WriteSecrets, DeleteSecrets}
	}
	if opts.Images == nil {
		opts.Images = []Image{{ID: "img_fakedefault00000001", Name: "daytona-default", Status: "ready", Default: true}}
	}
	s := &Server{
		opts:      opts,
		key:       opts.Key,
		images:    append([]Image(nil), opts.Images...),
		sandboxes: map[string]*sandbox{},
		secrets:   map[string]*secret{},
		idem:      map[string]idempotent{},
		perms:     map[string]bool{},
	}
	for _, p := range opts.Permissions {
		s.perms[p] = true
	}
	return s
}

// ServeHTTP records the request, applies the faults that match it, and
// answers it.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	r.Body = io.NopCloser(bytes.NewReader(body))
	w.Header().Set(TraceHeader, newToken("trace"))

	s.mu.Lock()
	s.requests = append(s.requests, Request{
		Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery,
		Authorization: r.Header.Get("Authorization"), Body: body, Header: r.Header.Clone(),
	})
	fault := s.takeFault(r.Method, r.URL.Path)
	s.mu.Unlock()

	if fault != nil && fault.Mode == Respond {
		fault.write(w)
		return
	}
	recorder := &capture{header: http.Header{}, status: http.StatusOK}
	recorder.header.Set(TraceHeader, w.Header().Get(TraceHeader))
	s.route(recorder, r)
	if fault != nil {
		fault.afterAccept(w, r)
		if fault.Mode == Drop {
			return
		}
	}
	recorder.flush(w)
}

// route dispatches a request. Only the configuration is public: every other
// request needs the key.
func (s *Server) route(w http.ResponseWriter, r *http.Request) {
	if strings.TrimSuffix(r.URL.Path, "/") == "/config" && r.Method == http.MethodGet {
		s.config(w)
		return
	}
	s.mu.Lock()
	key := s.key
	s.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer "+key {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid or missing API key")
		return
	}
	path := strings.TrimSuffix(r.URL.Path, "/")
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	switch {
	case path == "/api-keys/current" && r.Method == http.MethodGet:
		s.currentKey(w)
	case path == "/usage/budget" && r.Method == http.MethodGet:
		s.usageBudget(w)
	case path == "/images" && r.Method == http.MethodGet, path == "/images/search" && r.Method == http.MethodGet:
		s.listImages(w, r)
	case len(parts) == 2 && parts[0] == "images" && r.Method == http.MethodGet:
		s.getImage(w, parts[1])
	case len(parts) == 3 && parts[0] == "sandboxes" && parts[2] == "secrets" && r.Method == http.MethodGet:
		s.getSandboxSecrets(w, parts[1])
	case len(parts) == 3 && parts[0] == "sandboxes" && parts[2] == "secrets" && r.Method == http.MethodPut:
		s.setSandboxSecrets(w, r, parts[1])
	case len(parts) == 2 && parts[0] == "secrets" && r.Method == http.MethodPut:
		s.setSecret(w, r, parts[1])
	case len(parts) == 2 && parts[0] == "secrets" && r.Method == http.MethodGet:
		s.getSecret(w, parts[1])
	case len(parts) == 2 && parts[0] == "secrets" && r.Method == http.MethodDelete:
		s.deleteSecret(w, parts[1])
	case path == "/sandboxes" && r.Method == http.MethodPost:
		s.createSandbox(w, r)
	case path == "/sandboxes" && r.Method == http.MethodGet, path == "/sandboxes/search" && r.Method == http.MethodGet:
		s.listSandboxes(w, r)
	case len(parts) == 2 && parts[0] == "sandboxes" && r.Method == http.MethodGet:
		s.getSandbox(w, parts[1])
	case len(parts) == 2 && parts[0] == "sandboxes" && r.Method == http.MethodDelete:
		s.act(w, parts[1], "delete")
	case len(parts) == 3 && parts[0] == "sandboxes" && r.Method == http.MethodPost && isAction(parts[2]):
		s.act(w, parts[1], parts[2])
	default:
		writeError(w, http.StatusNotFound, "NOT_FOUND", "no such route")
	}
}

// allowed reports whether the key holds a permission, answering 403 if not.
func (s *Server) allowed(w http.ResponseWriter, permission string) bool {
	s.mu.Lock()
	held := s.perms[permission]
	s.mu.Unlock()
	if held {
		return true
	}
	writeError(w, http.StatusForbidden, "FORBIDDEN", "the API key lacks "+permission)
	return false
}

// now is the fake's clock.
func (s *Server) now() time.Time { return s.opts.Now().Add(s.offset).UTC() }

// Advance moves the clock forward, so state changes that take Latency finish.
func (s *Server) Advance(d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.offset += d
}

// SetPermissions replaces the permissions the key holds.
func (s *Server) SetPermissions(names ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.perms = map[string]bool{}
	for _, name := range names {
		s.perms[name] = true
	}
}

// SetKey changes the bearer token the server accepts.
func (s *Server) SetKey(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.key = key
}

// SetBudget sets what the budget endpoint answers.
func (s *Server) SetBudget(budget Budget) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.budget = &budget
}

// Requests returns the requests received so far, oldest first.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Request(nil), s.requests...)
}

// ResetRequests forgets the recorded requests.
func (s *Server) ResetRequests() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = nil
}

// capture holds a response until the faults have had their say.
type capture struct {
	header http.Header
	status int
	body   bytes.Buffer
}

// Header implements http.ResponseWriter.
func (c *capture) Header() http.Header { return c.header }

// Write implements http.ResponseWriter.
func (c *capture) Write(p []byte) (int, error) { return c.body.Write(p) }

// WriteHeader implements http.ResponseWriter.
func (c *capture) WriteHeader(status int) { c.status = status }

// flush sends the held response.
func (c *capture) flush(w http.ResponseWriter) {
	for key, values := range c.header {
		w.Header()[key] = values
	}
	w.WriteHeader(c.status)
	_, _ = w.Write(c.body.Bytes())
}

// writeJSON answers with a JSON body.
func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// writeError answers with the contract's error envelope.
func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"code": code, "message": message, "source": "DAYTONA_API", "trace_id": w.Header().Get(TraceHeader),
	})
}

// newToken returns a random identifier with a prefix.
func newToken(prefix string) string {
	raw := make([]byte, 9)
	_, _ = rand.Read(raw)
	return prefix + "_" + hex.EncodeToString(raw)
}

// timestamp formats a time as the contract does.
func timestamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }
