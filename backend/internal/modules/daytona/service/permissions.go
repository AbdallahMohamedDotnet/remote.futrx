package service

import (
	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
)

// PermissionDefinitions declares the permissions this service enforces. The
// composition root registers them. None is granted by default; only create and
// chats.run can be handed on by someone who holds them.
func PermissionDefinitions() []coreaccess.Definition {
	platform := []coreaccess.ScopeKind{coreaccess.ScopePlatform}
	return []coreaccess.Definition{
		{Key: daytona.PermissionConnectionManage, Description: "Connect Remote to a Daytona account and set the limits on sandboxes.", Scopes: platform, Baseline: coreaccess.BaselineNone},
		{Key: daytona.PermissionSandboxesView, Description: "See every sandbox in the Daytona project.", Scopes: platform, Baseline: coreaccess.BaselineNone},
		{Key: daytona.PermissionSandboxesManage, Description: "Start, stop, pause, resume, and delete any sandbox Remote created.", Scopes: platform, Baseline: coreaccess.BaselineNone},
		{Key: daytona.PermissionSandboxesCreate, Description: "Create Daytona sandboxes and operate your own.", Scopes: platform, Baseline: coreaccess.BaselineNone, Delegable: true},
		{Key: daytona.PermissionImagesManage, Description: "See every image in the Daytona project.", Scopes: platform, Baseline: coreaccess.BaselineNone},
		{Key: daytona.PermissionUsageView, Description: "See Daytona spending and how many sandboxes exist.", Scopes: platform, Baseline: coreaccess.BaselineNone},
		{Key: daytona.PermissionChatsRun, Description: "Run this project's chats in Daytona sandboxes.", Scopes: []coreaccess.ScopeKind{coreaccess.ScopeProject}, Baseline: coreaccess.BaselineNone, Delegable: true},
	}
}
