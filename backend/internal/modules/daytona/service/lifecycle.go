package service

import (
	"context"
	"errors"
	"slices"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
)

// lifecycle finds one sandbox for a caller and changes its state.
type lifecycle struct {
	store  Store
	remote Remote
	access access
	ledger ledger
}

// resolved is a sandbox the caller may reach, with what was read to decide.
// When resolving fails it holds what was known by then, such as the record.
type resolved struct {
	sandbox daytona.Sandbox
	record  *daytona.Record
	conn    daytona.Connection
	remote  daytona.RemoteSandbox
	viewer  viewer
	// operate says whether the caller may change the sandbox.
	operate bool
}

// resolve authorizes the caller for the action from the ledger alone, without
// calling Daytona, and answers ErrNotFound to a caller who may not know the
// sandbox exists. Then it reads the sandbox live. A caller who can see but not
// do the action gets ErrForbidden, and a sandbox this installation did not
// create can be seen but not changed (ErrForeign). It records nothing.
func (l lifecycle) resolve(ctx context.Context, caller coreaccess.Caller, id, action string) (resolved, error) {
	ident, err := l.access.identify(ctx, caller)
	if err != nil {
		return resolved{}, err
	}
	conn, configured, err := l.store.Connection(ctx)
	if err != nil {
		return resolved{}, err
	}
	if !configured {
		return resolved{}, daytona.ErrNotConfigured
	}
	rt, err := l.access.rights(ctx)
	if err != nil {
		return resolved{}, err
	}
	state, err := l.store.State(ctx)
	if err != nil {
		return resolved{}, err
	}
	var record *daytona.Record
	if daytona.ValidID(id) {
		record = state.Bound(conn.ProjectID, id)
	}
	operate, err := l.access.operates(ctx, rt, ident, record)
	if err != nil {
		return resolved{}, err
	}
	found := resolved{record: record, conn: conn, operate: operate}
	switch {
	case !daytona.ValidID(id) || (!operate && !rt.view):
		return found, daytona.ErrNotFound
	case action != daytona.ActionView && !operate:
		return found, daytona.ErrForbidden
	}
	remote, err := l.remote.Get(ctx, conn, id)
	if errors.Is(err, daytona.ErrNotFound) || (err == nil && remote.State == daytona.StateDestroyed) {
		l.ledger.drop(ctx, record)
		return found, daytona.ErrNotFound
	}
	if err != nil {
		return found, err
	}
	if action != daytona.ActionView && remote.Labels[daytona.LabelInstance] != state.InstanceID {
		return found, daytona.ErrForeign
	}
	found.remote = remote
	found.viewer = viewer{ident: ident, key: conn.APIKey, state: state}
	found.sandbox = present(found.viewer, operate, record, remote)
	return found, nil
}

// apply checks the state of a resolved sandbox, sends the action to Daytona
// without waiting for it, and returns a fresh read.
func (l lifecycle) apply(ctx context.Context, found resolved, action string) (daytona.Sandbox, error) {
	if !found.viewer.state.Limits.Enabled && (action == daytona.ActionStart || action == daytona.ActionResume) {
		return daytona.Sandbox{}, daytona.ErrDisabled
	}
	if !slices.Contains(found.remote.State.Allows(), action) {
		return daytona.Sandbox{}, daytona.ErrState
	}
	// The change must finish even if the browser goes away.
	changeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), daytona.MutationTimeout)
	defer cancel()
	id := found.remote.ID
	err := l.send(changeCtx, found.conn, id, action)
	if errors.Is(err, daytona.ErrNotFound) {
		l.ledger.drop(ctx, found.record)
		if action == daytona.ActionDelete {
			return daytona.Sandbox{}, nil
		}
		return daytona.Sandbox{}, daytona.ErrNotFound
	}
	if err != nil {
		return daytona.Sandbox{}, err
	}
	if action == daytona.ActionDelete {
		l.ledger.markDeleting(ctx, found.record)
		return daytona.Sandbox{}, nil
	}
	fresh, err := l.remote.Get(changeCtx, found.conn, id)
	if err != nil {
		return found.sandbox, nil
	}
	return present(found.viewer, found.operate, found.record, fresh), nil
}

// send sends one lifecycle action to Daytona.
func (l lifecycle) send(ctx context.Context, conn daytona.Connection, id, action string) error {
	switch action {
	case daytona.ActionStart:
		return l.remote.Start(ctx, conn, id)
	case daytona.ActionStop:
		return l.remote.Stop(ctx, conn, id)
	case daytona.ActionPause:
		return l.remote.Pause(ctx, conn, id)
	case daytona.ActionResume:
		return l.remote.Resume(ctx, conn, id)
	}
	return l.remote.Delete(ctx, conn, id)
}
