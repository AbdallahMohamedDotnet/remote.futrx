package main

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	applicationsservice "github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
	daytonaservice "github.com/futrx-com/remote.futrx.com/internal/modules/daytona/service"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// daytonaRoutes owns the boundary between installation lifecycle and HTTP.
type daytonaRoutes struct {
	apps    *applicationsservice.Service
	handler routeRegistrar
}

// daytonaRuntime obtains the execution profile from the installed Go plugin.
type daytonaRuntime struct{ apps *applicationsservice.Service }

// RegisterRoutes checks installation on every request, including WS upgrades.
func (g daytonaRoutes) RegisterRoutes(mux *http.ServeMux) {
	routes := http.NewServeMux()
	g.handler.RegisterRoutes(routes)
	mux.HandleFunc("/api/daytona/", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := coretransport.RequireCaller(w, r); !ok {
			return
		}
		if !daytonaInstalled(r.Context(), g.apps, "") {
			switch {
			case r.Method == http.MethodGet && r.URL.Path == daytona.StatusRoute:
				coretransport.SendJSON(w, http.StatusOK, daytona.Status{})
			case r.Method == http.MethodGet && r.URL.Path == daytona.ChatOptionsRoute:
				coretransport.SendJSON(w, http.StatusOK, daytona.ChatOptions{Providers: []daytona.ChatProvider{}})
			default:
				coretransport.SendErr(w, http.StatusServiceUnavailable, "Install and start Daytona in Applications.")
			}
			return
		}
		routes.ServeHTTP(w, r)
	})
}

// daytonaInstances requires a global installation. An optional project
// profile can further restrict it. A stopped override never widens access.
func daytonaInstances(ctx context.Context, apps *applicationsservice.Service, project string) []string {
	if apps == nil {
		return nil
	}
	global, err := apps.ListGlobal(ctx)
	if err != nil {
		return nil
	}
	var ids []string
	for _, app := range global {
		if app.ApplicationID == "daytona" && app.Status == applications.StatusRunning {
			ids = append(ids, app.ID)
		}
	}
	if len(ids) != 1 {
		return nil
	}
	if project == "" {
		return ids
	}
	local, err := apps.ListProject(ctx, project)
	if err != nil {
		return nil
	}
	for _, app := range local {
		if app.ApplicationID == "daytona" {
			if app.Status != applications.StatusRunning {
				return nil
			}
			ids = append(ids, app.ID)
		}
	}
	return ids
}

// daytonaInstalled checks live instance records, never a cached browser flag.
func daytonaInstalled(ctx context.Context, apps *applicationsservice.Service, projectID string) bool {
	return len(daytonaInstances(ctx, apps, projectID)) > 0
}

// plan passes only resource ceilings and the requested provider to the
// application. Caller identity and grants come from Remote's runtime.
func (d daytonaRuntime) plan(ctx context.Context, caller coreaccess.Caller, project, provider string, limits daytona.Limits) (daytonaservice.ChatPlan, error) {
	var empty daytonaservice.ChatPlan
	instances := daytonaInstances(ctx, d.apps, project)
	if len(instances) == 0 {
		return empty, daytona.ErrDisabled
	}
	plan := daytonaservice.ChatPlan{CPU: limits.MaxCPU, Memory: limits.MaxMemoryGiB, Disk: limits.MaxDiskGiB}
	for i, id := range instances {
		request := api.Request{Method: http.MethodGet, Path: "capabilities"}
		if provider != "" {
			request.Method, request.Path = http.MethodPost, "plan"
			request.Body, _ = json.Marshal(map[string]any{"provider": provider, "maxCpu": plan.CPU, "maxMemoryGiB": plan.Memory, "maxDiskGiB": plan.Disk})
		}
		response, err := d.apps.CallBackend(ctx, id, request, caller)
		var next daytonaservice.ChatPlan
		if err != nil || response.Status != http.StatusOK || json.Unmarshal(response.Body, &next) != nil || !daytona.ValidCPU(next.CPU) || next.Memory < 1 || next.Disk < 1 {
			return empty, daytona.ErrDisabled
		}
		if i == 0 {
			plan.Providers = next.Providers
		} else {
			plan.Providers = slices.DeleteFunc(plan.Providers, func(p string) bool { return !slices.Contains(next.Providers, p) })
		}
		if provider != "" && !slices.Contains(plan.Providers, provider) {
			return empty, daytona.ErrForbidden
		}
		plan.CPU, plan.Memory, plan.Disk = min(plan.CPU, next.CPU), min(plan.Memory, next.Memory), min(plan.Disk, next.Disk)
	}
	return plan, nil
}
