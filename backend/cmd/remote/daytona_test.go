package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	auth "github.com/futrx-com/remote.futrx.com/internal/modules/auth"
	authservice "github.com/futrx-com/remote.futrx.com/internal/modules/auth/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
	daytonatransport "github.com/futrx-com/remote.futrx.com/internal/modules/daytona/transport"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/modules/project/service"
	projectstorage "github.com/futrx-com/remote.futrx.com/internal/modules/project/storage"
	"github.com/futrx-com/remote.futrx.com/internal/modules/user"
	userservice "github.com/futrx-com/remote.futrx.com/internal/modules/user/service"
	"github.com/futrx-com/remote.futrx.com/pkg/applicationtest"
	"github.com/futrx-com/remote.futrx.com/pkg/daytonatest"
)

// daytonaWiring exercises the handler with real authentication, authorization,
// and a fake upstream. TestDaytonaInstall covers the installation gate.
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
	if err := perms.ReplaceApplicationDefinitions(daytonatest.Permissions()); err != nil {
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
		Daytona:    daytonatransport.New(service),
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

func TestDaytonaStoredPermissionsSurviveCatalogMigration(t *testing.T) {
	dir := t.TempDir()
	stored := `{"version":1,
		"assignments":[{"id":"a","userEmail":"a@example.com","permission":"daytona.sandboxes.create","effect":"allow","scope":{"kind":"platform"}}],
		"roles":[{"id":"r","name":"restricted","rules":[{"permission":"daytona.chats.run","effect":"deny"}]}]}`
	if err := os.WriteFile(filepath.Join(dir, "permissions.json"), []byte(stored), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	var auditSize int64
	for boot := range 2 {
		service, err := newPermissionService(ctx, dir, testIdentity{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := service.ReplaceApplicationDefinitions(daytonatest.Permissions()); err != nil {
			t.Fatal(err)
		}
		store, err := coreaccess.NewFileStore(dir)
		if err != nil {
			t.Fatal(err)
		}
		state, err := store.Load(ctx)
		if err != nil {
			t.Fatal(err)
		}
		role, ok := state.Role("r")
		if !ok || len(role.Rules) != 1 || role.Rules[0].Permission != daytona.PermissionChatsRun || role.Rules[0].Effect != coreaccess.Deny {
			t.Fatalf("role deny lost: %+v", role)
		}
		if len(state.Assignments) != 1 || state.Assignments[0].Permission != daytona.PermissionSandboxesCreate || state.Assignments[0].Effect != coreaccess.Allow {
			t.Fatalf("assignment lost: %+v", state.Assignments)
		}
		info, err := os.Stat(filepath.Join(dir, "permission-audit.jsonl"))
		if err != nil {
			t.Fatal(err)
		}
		if boot > 0 && info.Size() != auditSize {
			t.Fatal("second boot rewrote policy")
		}
		auditSize = info.Size()
	}
}

func TestDaytonaPermissionsComeFromCatalog(t *testing.T) {
	registry, err := coreaccess.NewRegistry(permissionDefinitions()...)
	if err != nil {
		t.Fatal(err)
	}
	for _, def := range registry.Definitions() {
		if strings.HasPrefix(string(def.Key), "daytona.") {
			t.Errorf("native Daytona permission still registered: %s", def.Key)
		}
	}
	catalog := applicationtest.Registry(t)
	if _, ok := catalog.Get("daytona"); !ok {
		t.Skip("stage the private Daytona package to check the manifest")
	}
	if err := registerApplicationPermissions(registry, catalog); err != nil {
		t.Fatal(err)
	}
	for _, key := range []coreaccess.Key{
		daytona.PermissionConnectionManage, daytona.PermissionSandboxesView,
		daytona.PermissionSandboxesManage, daytona.PermissionSandboxesCreate,
		daytona.PermissionImagesManage, daytona.PermissionUsageView, daytona.PermissionChatsRun,
	} {
		scope := coreaccess.ScopePlatform
		if key == daytona.PermissionChatsRun {
			scope = coreaccess.ScopeProject
		}
		def, ok := registry.Lookup(key)
		if !ok || def.Delegable || def.Baseline != coreaccess.BaselineNone || len(def.Scopes) != 1 || def.Scopes[0] != scope {
			t.Errorf("expected a non-delegable %s permission %s with no baseline access, got %+v", scope, key, def)
		}
	}
}
