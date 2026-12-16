package service

import (
	"context"
	"errors"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
)

// access answers who the caller is and what the permission service lets them
// do. It is the one place that asks the authorizer.
type access struct {
	authorizer    Authorizer
	registrations Registrations
}

// identity is the signed-in user as the service knows them: who they are and
// when they were registered, which together say what they own.
type identity struct {
	email        string
	registeredAt int64
	registered   bool
}

// rights are the platform permissions that widen what a caller sees.
type rights struct {
	view   bool
	manage bool
}

// identify checks that the signed-in user is the actor the permission checks
// will be made for, and looks up when they were registered. A context
// without an actor, or with another user's, is refused.
func (a access) identify(ctx context.Context, caller coreaccess.Caller) (identity, error) {
	actor, ok := coreaccess.ActorFromContext(ctx)
	email := coreaccess.NormalizeEmail(caller.Email)
	if !ok || email == "" || (!actor.IsSystem() && actor.Email != email) {
		return identity{}, daytona.ErrForbidden
	}
	registeredAt, registered, err := a.registrations.Registration(ctx, email)
	if err != nil {
		return identity{}, err
	}
	return identity{email: email, registeredAt: registeredAt, registered: registered}, nil
}

// allowed reports whether the actor holds a permission at a scope. A denial is
// false; any other failure is returned.
func (a access) allowed(ctx context.Context, key string, scope coreaccess.Scope) (bool, error) {
	err := a.authorizer.Require(ctx, coreaccess.Check{Permission: coreaccess.Key(key), Scope: scope})
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, coreaccess.ErrDenied), errors.Is(err, coreaccess.ErrActorRequired):
		return false, nil
	}
	return false, err
}

// platform reports whether the actor holds a platform permission.
func (a access) platform(ctx context.Context, key string) (bool, error) {
	return a.allowed(ctx, key, coreaccess.PlatformScope())
}

// rights reads the actor's view and manage permissions. Managing includes
// viewing.
func (a access) rights(ctx context.Context) (rights, error) {
	manage, err := a.platform(ctx, daytona.PermissionSandboxesManage)
	if err != nil {
		return rights{}, err
	}
	view, err := a.platform(ctx, daytona.PermissionSandboxesView)
	if err != nil {
		return rights{}, err
	}
	return rights{view: view || manage, manage: manage}, nil
}

// mayRun reports whether an owner may still use their sandbox: they hold the
// permission to create sandboxes, or to run chats of the sandbox's project.
func (a access) mayRun(ctx context.Context, record daytona.Record) (bool, error) {
	create, err := a.platform(ctx, daytona.PermissionSandboxesCreate)
	if err != nil || create {
		return create, err
	}
	if record.ProjectID == "" {
		return false, nil
	}
	return a.allowed(ctx, daytona.PermissionChatsRun, coreaccess.ProjectScope(record.ProjectID))
}

// operates reports whether the user may change the sandbox of record: a
// holder of the manage permission may change any, and an owner may change
// their own while they may still run it. A sandbox without a record can only
// be changed by a manager.
func (a access) operates(ctx context.Context, rt rights, ident identity, record *daytona.Record) (bool, error) {
	if rt.manage {
		return true, nil
	}
	if record == nil || !ident.registered || !record.OwnedBy(ident.email, ident.registeredAt) {
		return false, nil
	}
	return a.mayRun(ctx, *record)
}

// require returns ErrForbidden unless the actor holds one of the platform
// permissions.
func (a access) require(ctx context.Context, keys ...string) error {
	for _, key := range keys {
		ok, err := a.platform(ctx, key)
		if err != nil {
			return err
		}
		if ok {
			return nil
		}
	}
	return daytona.ErrForbidden
}

// can computes what the caller may do, for the status. Failures count as no.
func (a access) can(ctx context.Context) daytona.Can {
	has := func(key string) bool {
		ok, _ := a.platform(ctx, key)
		return ok
	}
	return daytona.Can{
		ManageConnection: has(daytona.PermissionConnectionManage),
		ViewAll:          has(daytona.PermissionSandboxesView) || has(daytona.PermissionSandboxesManage),
		ManageAll:        has(daytona.PermissionSandboxesManage),
		Create:           has(daytona.PermissionSandboxesCreate),
		ManageImages:     has(daytona.PermissionImagesManage),
		ViewUsage:        has(daytona.PermissionUsageView),
	}
}
