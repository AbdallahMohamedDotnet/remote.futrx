package main

import (
	"context"

	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona/integration/daytonaapi"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona/integration/gitrepo"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona/integration/sshgateway"
	daytonaservice "github.com/futrx-com/remote.futrx.com/internal/modules/daytona/service"
	daytonatransport "github.com/futrx-com/remote.futrx.com/internal/modules/daytona/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
)

// newDaytonaRoutes returns the Daytona routes.
func newDaytonaRoutes(deps httpDependencies) daytonaRoutes {
	return daytonaRoutes{apps: deps.Services.Applications, handler: daytonatransport.New(deps.Services.Daytona)}
}

// newDaytonaService opens the Daytona module over its files in dataDir. The
// user service says when each user was registered, and the project service
// whether a project exists.
func newDaytonaService(
	dataDir string,
	users daytonaservice.Registrations,
	projects daytonaservice.Projects,
	authorizer daytonaservice.Authorizer,
	auditLog coreaudit.Recorder,
) (*daytonaservice.Service, error) {
	return daytonaservice.Open(
		dataDir, daytonaapi.New(), users, projects,
		daytonaservice.WithAuthorizer(authorizer),
		daytonaservice.WithAudit(auditLog),
		daytonaservice.WithHostKeyReader(sshgateway.New()),
	)
}

// projectInspection finds the server-owned workspace before examining its Git metadata.
func projectInspection(projects daytonaservice.Projects) func(context.Context, string) (daytona.Repository, error) {
	return func(ctx context.Context, id string) (daytona.Repository, error) {
		meta, err := projects.Get(ctx, project.ID(id))
		if err != nil {
			return daytona.Repository{}, err
		}
		return gitrepo.Inspect(ctx, meta.Cwd)
	}
}
