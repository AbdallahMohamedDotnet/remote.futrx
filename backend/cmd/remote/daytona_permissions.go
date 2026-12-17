package main

import (
	"context"
	"time"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
)

// migrateDaytonaPermissions preserves existing allows and denies before the
// registry rejects the retired native keys. No events means no file write.
func migrateDaytonaPermissions(ctx context.Context, store rbac.Repository, registry *rbac.Registry) error {
	keys := map[rbac.Key]rbac.Key{
		"daytona.connection.manage": daytona.PermissionConnectionManage,
		"daytona.sandboxes.view":    daytona.PermissionSandboxesView,
		"daytona.sandboxes.manage":  daytona.PermissionSandboxesManage,
		"daytona.sandboxes.create":  daytona.PermissionSandboxesCreate,
		"daytona.images.manage":     daytona.PermissionImagesManage,
		"daytona.usage.view":        daytona.PermissionUsageView,
		"daytona.chats.run":         daytona.PermissionChatsRun,
	}
	return store.Mutate(ctx, func(state rbac.State) (rbac.State, []rbac.AuditEvent, error) {
		var events []rbac.AuditEvent
		rename := func(key *rbac.Key, event rbac.AuditEvent) {
			if next, ok := keys[*key]; ok {
				event.At = time.Now().UnixMilli()
				event.Actor = rbac.SystemActorName
				event.Permission = next
				event.Detail = "Migrated from " + string(*key)
				events = append(events, event)
				*key = next
			}
		}
		for i := range state.Assignments {
			a := &state.Assignments[i]
			rename(&a.Permission, rbac.AuditEvent{Operation: rbac.AuditAssignmentSet, TargetUser: a.UserEmail, Scope: a.Scope, NewEffect: a.Effect})
		}
		for _, role := range state.Roles {
			for i := range role.Rules {
				rename(&role.Rules[i].Permission, rbac.AuditEvent{Operation: rbac.AuditRoleUpdated, RoleID: role.ID})
			}
		}
		return state, events, rbac.ValidateAgainst(state, registry)
	})
}
