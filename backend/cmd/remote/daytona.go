package main

import (
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona/integration/daytonaapi"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona/integration/sshgateway"
	daytonaservice "github.com/futrx-com/remote.futrx.com/internal/modules/daytona/service"
	daytonatransport "github.com/futrx-com/remote.futrx.com/internal/modules/daytona/transport"
)

// newDaytonaRoutes returns the Daytona routes.
func newDaytonaRoutes(deps httpDependencies) *daytonatransport.Handler {
	return daytonatransport.New(deps.Services.Daytona)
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
