package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	applicationsservice "github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
	"github.com/futrx-com/remote.futrx.com/pkg/applicationtest"
)

func TestDaytonaInstall(t *testing.T) {
	catalog := applicationtest.Registry(t)
	app, ok := catalog.Get("daytona")
	if !ok && os.Getenv("REMOTE_TEST_DAYTONA_APP") != "1" {
		t.Skip("stage the private Daytona package to exercise installation")
	}
	if !ok || app.Backend == nil || app.UI == nil {
		t.Fatal("embedded Daytona application must include its backend and UI")
	}
	if app.GloballyInstalledInsideContainers || app.NeedsContainer() {
		t.Fatal("Daytona must install without container provisioning")
	}
	if testing.Short() {
		t.Skip("compiles and runs the embedded Daytona backend")
	}

	apps := newDaytonaTestApplications(t, catalog)
	mux := http.NewServeMux()
	newDaytonaRoutes(httpDependencies{Services: serverServices{Applications: apps}}).RegisterRoutes(mux)
	ctx := t.Context()
	caller := coreaccess.Caller{Email: "member@example.test"}
	const project = "aaaa1111"
	const other = "bbbb2222"
	checkAccess := func(global, local bool) {
		t.Helper()
		if got := daytonaInstalled(ctx, apps, ""); got != global {
			t.Fatalf("global access = %v, want %v", got, global)
		}
		if got := daytonaInstalled(ctx, apps, project); got != local {
			t.Fatalf("project access = %v, want %v", got, local)
		}
		if got := daytonaInstalled(ctx, apps, other); got != global {
			t.Fatalf("other project access = %v, want %v", got, global)
		}
	}
	runtime := daytonaRuntime{apps: apps}
	checkPlan := func(id, provider string, cpu float64, providers ...string) {
		t.Helper()
		plan, err := runtime.plan(ctx, caller, id, provider, daytona.DefaultLimits())
		if err != nil || plan.CPU != cpu || plan.Memory != 4 || plan.Disk != 8 || !slices.Equal(plan.Providers, providers) {
			t.Fatalf("plan for %s in %s = %+v, %v, want CPU %v, memory 4, disk 8, providers %v", provider, id, plan, err, cpu, providers)
		}
	}

	checkAccess(false, false)
	global, err := apps.Install(ctx, applicationsservice.InstallRequest{ApplicationID: app.ID, Scope: applications.ScopeGlobal})
	if err != nil {
		t.Fatalf("install global: %v", err)
	}
	checkAccess(true, true)
	checkDaytonaCapabilities(t, apps, global.ID, caller)
	checkPlan(project, "codex", 2, "claude", "codex")

	local, err := apps.Install(ctx, applicationsservice.InstallRequest{
		ApplicationID: app.ID,
		Scope:         applications.ScopeProject,
		ProjectID:     project,
		Env:           map[string]string{"CHAT_PROVIDERS": "claude", "CHAT_CPU": "1"},
	})
	if err != nil {
		t.Fatalf("install project: %v", err)
	}
	checkAccess(true, true)
	checkPlan(project, "claude", 1, "claude")
	if _, err := runtime.plan(ctx, caller, project, "codex", daytona.DefaultLimits()); err == nil {
		t.Fatal("project override allowed codex")
	}
	checkPlan(other, "codex", 2, "claude", "codex")

	if _, err := apps.Stop(ctx, local.ID); err != nil {
		t.Fatalf("stop project: %v", err)
	}
	checkAccess(true, false)
	if _, err := runtime.plan(ctx, caller, project, "claude", daytona.DefaultLimits()); !errors.Is(err, daytona.ErrDisabled) {
		t.Fatalf("stopped project plan error = %v, want disabled", err)
	}
	checkPlan(other, "codex", 2, "claude", "codex")
	if _, err := apps.Start(ctx, local.ID); err != nil {
		t.Fatalf("restart project: %v", err)
	}
	checkPlan(project, "claude", 1, "claude")

	if _, err := apps.Stop(ctx, global.ID); err != nil {
		t.Fatalf("stop global: %v", err)
	}
	checkAccess(false, false)
	checkDaytonaSandboxBlocked(t, mux, caller)
	if _, err := apps.Start(ctx, global.ID); err != nil {
		t.Fatalf("restart global: %v", err)
	}
	checkAccess(true, true)
	checkPlan(project, "claude", 1, "claude")
	if err := apps.Uninstall(ctx, local.ID); err != nil {
		t.Fatalf("uninstall project: %v", err)
	}
	checkPlan(project, "codex", 2, "claude", "codex")
	if err := apps.Uninstall(ctx, global.ID); err != nil {
		t.Fatalf("uninstall global: %v", err)
	}
	checkAccess(false, false)
	checkDaytonaSandboxBlocked(t, mux, caller)
}

func checkDaytonaCapabilities(t *testing.T, apps *applicationsservice.Service, id string, caller coreaccess.Caller) {
	t.Helper()
	request := api.Request{Method: http.MethodGet, Path: "capabilities"}
	desc, err := apps.DescribeBackend(t.Context(), id, caller)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(desc.Descriptor.Routes, func(route api.Route) bool {
		return route.Method == request.Method && route.Path == request.Path
	}) {
		t.Fatalf("GET capabilities missing from %v", desc.Descriptor.Routes)
	}
	response, err := apps.CallBackend(t.Context(), id, request, caller)
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Providers []string `json:"providers"`
	}
	if response.Status != http.StatusOK || json.Unmarshal(response.Body, &body) != nil || !slices.Equal(body.Providers, []string{"claude", "codex"}) {
		t.Fatalf("GET capabilities = %d %s", response.Status, response.Body)
	}
}

func newDaytonaTestApplications(t *testing.T, catalog *applicationsservice.Catalog) *applicationsservice.Service {
	t.Helper()
	goTool := os.Getenv("REMOTE_APPLICATION_GO")
	if goTool == "" {
		goTool = "go"
	}
	tool, err := exec.LookPath(goTool)
	if err != nil {
		t.Skipf("no Go toolchain available: %v", err)
	}
	root := t.TempDir()
	// Share the toolchain cache while isolating binaries and instance data.
	if out, err := exec.CommandContext(t.Context(), tool, "env", "GOCACHE").Output(); err == nil {
		if cache := strings.TrimSpace(string(out)); filepath.IsAbs(cache) {
			if err := os.Symlink(cache, filepath.Join(root, "build-cache")); err != nil {
				t.Fatal(err)
			}
		}
	}
	host := newApplicationBackends(root, catalog, tool, os.Environ, nil)
	t.Cleanup(host.Shutdown)
	apps, err := applicationsservice.Open(t.TempDir(), catalog, nil, nil, nil, applicationsservice.WithBackendHost(host))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(apps.Close)
	return apps
}

func checkDaytonaSandboxBlocked(t *testing.T, mux *http.ServeMux, caller coreaccess.Caller) {
	t.Helper()
	check := func(ctx context.Context, want int) {
		t.Helper()
		req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/daytona/sandboxes", strings.NewReader("{}"))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("POST %s = %d, want %d: %s", req.URL.Path, rec.Code, want, rec.Body.String())
		}
	}
	check(t.Context(), http.StatusUnauthorized)
	check(coretransport.WithCaller(t.Context(), caller), http.StatusServiceUnavailable)
}
