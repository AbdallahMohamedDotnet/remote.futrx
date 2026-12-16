package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	auth "github.com/futrx-com/remote.futrx.com/internal/modules/auth"
	authservice "github.com/futrx-com/remote.futrx.com/internal/modules/auth/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/modules/project/service"
	projectstorage "github.com/futrx-com/remote.futrx.com/internal/modules/project/storage"
	"github.com/futrx-com/remote.futrx.com/internal/modules/user"
	userservice "github.com/futrx-com/remote.futrx.com/internal/modules/user/service"
	"github.com/futrx-com/remote.futrx.com/pkg/daytonatest"
)

// daytonaWiring is the Daytona module as the server wires it: the real user,
// project, and permission services, the real auth middleware and router, and
// the real adapter, against the Daytona fake.
type daytonaWiring struct {
	t        *testing.T
	handler  http.Handler
	fake     *daytonatest.Server
	fakeURL  string
	sessions map[string]string
	perms    *coreaccess.Service
	audit    *coreaudit.Service
}

// newDaytonaWiring builds the wiring with an administrator, a member, and a
// stranger, all registered, and nobody holding a Daytona permission but the
// administrator's own.
func newDaytonaWiring(t *testing.T) *daytonaWiring {
	t.Helper()
	ctx := context.Background()
	users, err := userservice.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for email, role := range map[string]user.Role{"admin@example.com": user.RoleAdmin, "member@example.com": "", "stranger@example.com": ""} {
		if _, err := users.Add(ctx, email, role, ""); err != nil {
			t.Fatal(err)
		}
	}
	authService, err := newAuth(ctx, t.TempDir(), users, "https://remote.example.com", authOptions{
		PendingLoginTTL: time.Minute, EnrollmentTTL: time.Minute, RecoveryCodeCount: 10,
		SessionHistoryLimit: 20, SetupTokenTTL: time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}
	access, err := projectstorage.NewAccessStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo, err := projectstorage.NewWithWorkspaceRoot(t.TempDir(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	projects := projectservice.New(repo, projectservice.ContainerDependencies{}, nil, access)
	perms, err := newPermissionService(ctx, t.TempDir(), userDirectoryAdapter{users: users}, projectMembership{projects: projects})
	if err != nil {
		t.Fatal(err)
	}
	store, err := coreaudit.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	auditLog := coreaudit.New(store)
	service, err := newDaytonaService(t.TempDir(), users, projects, perms, auditLog)
	if err != nil {
		t.Fatal(err)
	}
	fake := daytonatest.New(daytonatest.Options{})
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)

	w := &daytonaWiring{t: t, fake: fake, fakeURL: server.URL, sessions: map[string]string{}, perms: perms, audit: auditLog}
	w.handler = newRouter(routes{
		Daytona:    newDaytonaRoutes(httpDependencies{Services: serverServices{Daytona: service}}),
		Middleware: newAuthMiddleware(authService),
	})
	for _, email := range []string{"admin@example.com", "member@example.com", "stranger@example.com"} {
		cookie, err := authService.IssueSession(ctx, authservice.User{Email: email, Sub: email}, auth.SignInMethodGoogle, "", "")
		if err != nil {
			t.Fatal(err)
		}
		w.sessions[email] = cookie
	}
	return w
}

// call sends a request as a signed-in user, or as nobody when user is empty.
func (w *daytonaWiring) call(user, method, path string, body any) (int, []byte) {
	w.t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			w.t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	request := httptest.NewRequest(method, path, reader)
	if user != "" {
		request.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: w.sessions[user]})
	}
	recorder := httptest.NewRecorder()
	w.handler.ServeHTTP(recorder, request)
	if strings.Contains(recorder.Body.String(), daytonatest.DefaultKey) {
		w.t.Fatalf("%s %s: the response holds the API key", method, path)
	}
	return recorder.Code, recorder.Body.Bytes()
}

// want fails unless the call answers with status, and returns the body.
func (w *daytonaWiring) want(status int, user, method, path string, body any) []byte {
	w.t.Helper()
	got, raw := w.call(user, method, path, body)
	if got != status {
		w.t.Fatalf("%s %s as %q = %d, want %d (%s)", method, path, user, got, status, raw)
	}
	return raw
}

// An administrator connects Daytona and turns it on, grants a member the
// right to create, and the member makes, stops, and deletes a sandbox through
// the real services and middleware. A stranger sees nothing, and nobody
// without a session sees anything.
func TestDaytonaThroughTheServerWiring(t *testing.T) {
	w := newDaytonaWiring(t)
	const admin, member, stranger = "admin@example.com", "member@example.com", "stranger@example.com"

	w.want(401, "", "GET", daytona.StatusRoute, nil)
	w.want(401, "", "GET", daytona.SandboxesRoute, nil)
	w.want(403, member, "PUT", daytona.ConnectionRoute, map[string]string{"apiUrl": w.fakeURL, "apiKey": daytonatest.DefaultKey})
	w.want(200, admin, "PUT", daytona.ConnectionRoute, map[string]string{"apiUrl": w.fakeURL, "apiKey": daytonatest.DefaultKey})
	limits := daytona.DefaultLimits()
	limits.Enabled = true
	w.want(200, admin, "PUT", daytona.LimitsRoute, limits)

	request := map[string]any{"name": "wired", "cpu": 1, "memoryGiB": 1, "diskGiB": 1}
	w.want(403, member, "POST", daytona.SandboxesRoute, request)
	_, err := w.perms.SetAssignment(coreaccess.ContextWithActor(context.Background(), coreaccess.UserActor(admin)), coreaccess.AssignmentInput{
		UserEmail: member, Permission: daytona.PermissionSandboxesCreate, Effect: coreaccess.Allow, Scope: coreaccess.PlatformScope(),
	})
	if err != nil {
		t.Fatal(err)
	}

	var made daytona.Sandbox
	if err := json.Unmarshal(w.want(201, member, "POST", daytona.SandboxesRoute, request), &made); err != nil {
		t.Fatal(err)
	}
	if made.ID == "" || !made.Owned || made.OwnerEmail != member {
		t.Fatalf("sandbox = %+v", made)
	}
	w.want(404, stranger, "GET", daytona.SandboxesRoute+"/"+made.ID, nil)
	w.want(404, stranger, "POST", daytona.SandboxesRoute+"/"+made.ID+"/stop", nil)
	var page daytona.SandboxPage
	if err := json.Unmarshal(w.want(200, stranger, "GET", daytona.SandboxesRoute, nil), &page); err != nil || len(page.Sandboxes) != 0 {
		t.Fatalf("the stranger's list = %+v, %v", page, err)
	}
	w.want(200, member, "POST", daytona.SandboxesRoute+"/"+made.ID+"/stop", nil)
	w.want(204, member, "DELETE", daytona.SandboxesRoute+"/"+made.ID, nil)
	if n := len(w.fake.Sandboxes()); n != 0 {
		t.Fatalf("Daytona holds %d sandboxes after the delete", n)
	}

	for _, action := range []string{coreaudit.ActionDaytonaConnectionUpdate, coreaudit.ActionDaytonaSandboxCreate, coreaudit.ActionDaytonaSandboxStop, coreaudit.ActionDaytonaSandboxDelete} {
		found, err := w.audit.Query(context.Background(), coreaudit.Query{Action: action})
		if err != nil || len(found.Entries) == 0 {
			t.Fatalf("audit %s: %+v, %v", action, found, err)
		}
	}
}

// The server never contains the Daytona fake or its command, and only the
// Daytona adapter imports Daytona's SDK.
func TestServerDependenciesAreSeparatedFromTheFake(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("the go command is not available")
	}
	command := exec.Command("go", "list", "-deps", "-f", "{{.ImportPath}} {{join .Imports \",\"}}", ".")
	raw, err := command.Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	const module = "github.com/futrx-com/remote.futrx.com/"
	importers := []string{}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		path, imports, _ := strings.Cut(line, " ")
		if strings.HasPrefix(path, module+"pkg/daytonatest") || strings.HasPrefix(path, module+"cmd/daytona-fake") {
			t.Fatalf("the server contains %s", path)
		}
		for _, imported := range strings.Split(imports, ",") {
			if strings.HasPrefix(imported, "go.daytona.com/sdk") && strings.HasPrefix(path, module) {
				importers = append(importers, path)
			}
		}
	}
	if len(importers) != 1 || importers[0] != module+"internal/modules/daytona/integration/daytonaapi" {
		t.Fatalf("packages importing the SDK = %v, want only the Daytona adapter", importers)
	}
}
