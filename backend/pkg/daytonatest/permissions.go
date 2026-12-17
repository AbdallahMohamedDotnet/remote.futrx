package daytonatest

import (
	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
)

// Permissions supplies the consumer contract for isolated server tests in
// checkouts without the private app. The install suite checks the real manifest.
func Permissions() []coreaccess.Definition {
	var defs []coreaccess.Definition
	for _, key := range []coreaccess.Key{
		daytona.PermissionConnectionManage, daytona.PermissionSandboxesView,
		daytona.PermissionSandboxesManage, daytona.PermissionSandboxesCreate,
		daytona.PermissionImagesManage, daytona.PermissionUsageView, daytona.PermissionChatsRun,
	} {
		scope := coreaccess.ScopePlatform
		if key == daytona.PermissionChatsRun {
			scope = coreaccess.ScopeProject
		}
		defs = append(defs, coreaccess.Definition{Key: key, Description: string(key), Scopes: []coreaccess.ScopeKind{scope}, Baseline: coreaccess.BaselineNone})
	}
	return defs
}
