package service

import (
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
)

// sandboxes lists sandboxes for a caller, joining Daytona's live data to the
// ledger.
type sandboxes struct {
	store  Store
	remote Remote
	access access
	ledger ledger
}

// viewer is who is looking at sandboxes, and the state they look at them in.
type viewer struct {
	ident identity
	key   daytona.Secret
	state daytona.State
}

// position is a position in the list of a user's sandboxes: the creation time
// and ID of the last sandbox of the previous page.
type position struct {
	set       bool
	createdAt int64
	id        string
}

// list returns one page of sandboxes. Scope "mine" lists the caller's own,
// newest first, and needs no permission. Scope "all" lists every sandbox in
// the Daytona project and needs the view or manage permission. A limit of
// zero is the default page size.
func (l sandboxes) list(ctx context.Context, caller coreaccess.Caller, scope, cursor string, limit int) (daytona.SandboxPage, error) {
	if limit == 0 {
		limit = daytona.DefaultPageSize
	}
	if limit < 1 || limit > daytona.MaxPageSize || (scope != daytona.ScopeMine && scope != daytona.ScopeAll) {
		return daytona.SandboxPage{}, fmt.Errorf("%w: limit must be 1 to %d and scope mine or all", daytona.ErrInvalid, daytona.MaxPageSize)
	}
	ident, err := l.access.identify(ctx, caller)
	if err != nil {
		return daytona.SandboxPage{}, err
	}
	rt, err := l.access.rights(ctx)
	if err != nil {
		return daytona.SandboxPage{}, err
	}
	if scope == daytona.ScopeAll && !rt.view {
		return daytona.SandboxPage{}, daytona.ErrForbidden
	}
	conn, configured, err := l.store.Connection(ctx)
	if err != nil {
		return daytona.SandboxPage{}, err
	}
	if !configured {
		return daytona.SandboxPage{}, daytona.ErrNotConfigured
	}
	state, err := l.store.State(ctx)
	if err != nil {
		return daytona.SandboxPage{}, err
	}
	v := viewer{ident: ident, key: conn.APIKey, state: state}
	if scope == daytona.ScopeAll {
		return l.listAll(ctx, conn, v, rt, cursor, limit)
	}
	return l.listMine(ctx, conn, v, cursor, limit)
}

// listAll lists the Daytona project's sandboxes, passing the cursor and limit
// to Daytona and joining the ledger to each. What the viewer may do with each
// is decided per sandbox.
func (l sandboxes) listAll(ctx context.Context, conn daytona.Connection, v viewer, rt rights, cursor string, limit int) (daytona.SandboxPage, error) {
	page, err := l.remote.Search(ctx, conn, daytona.RemoteSearch{Limit: limit, Cursor: cursor})
	if err != nil {
		return daytona.SandboxPage{}, err
	}
	out := daytona.SandboxPage{Sandboxes: []daytona.Sandbox{}, NextCursor: page.NextCursor}
	for _, remote := range page.Sandboxes {
		if remote.State == daytona.StateDestroyed {
			continue
		}
		record := v.state.Bound(conn.ProjectID, remote.ID)
		operate, err := l.access.operates(ctx, rt, v.ident, record)
		if err != nil {
			return daytona.SandboxPage{}, err
		}
		out.Sandboxes = append(out.Sandboxes, present(v, operate, record, remote))
	}
	return out, nil
}

// listMine lists the caller's own sandboxes. Daytona is asked once, by label;
// a sandbox the answer leaves out, or that is being deleted, is read by
// itself, because a search is not up to date. Only a read that says the
// sandbox is gone drops its record.
func (l sandboxes) listMine(ctx context.Context, conn daytona.Connection, v viewer, cursor string, limit int) (daytona.SandboxPage, error) {
	after, err := decodeCursor(cursor)
	if err != nil {
		return daytona.SandboxPage{}, err
	}
	records, err := l.ownRecords(ctx, conn, v)
	if err != nil {
		return daytona.SandboxPage{}, err
	}
	records = slices.DeleteFunc(records, func(r daytona.Record) bool { return after.set && !after.before(r) })
	page := daytona.SandboxPage{Sandboxes: []daytona.Sandbox{}}
	if len(records) == 0 {
		return page, nil
	}
	if len(records) > limit {
		records = records[:limit]
		page.NextCursor = encodeCursor(records[limit-1])
	}
	found, err := l.remote.Search(ctx, conn, daytona.RemoteSearch{
		Labels: map[string]string{
			daytona.LabelInstance: v.state.InstanceID,
			daytona.LabelOwner:    v.state.OwnerLabel(v.ident.email, v.ident.registeredAt),
		},
		Limit: daytona.ReconcilePageSize,
	})
	if err != nil {
		return daytona.SandboxPage{}, err
	}
	live := make(map[string]daytona.RemoteSandbox, len(found.Sandboxes))
	for _, remote := range found.Sandboxes {
		live[remote.ID] = remote
	}
	for i := range records {
		record := records[i]
		remote, ok := live[record.DaytonaID]
		if !ok || record.DeletingAt != 0 {
			if remote, err = l.remote.Get(ctx, conn, record.DaytonaID); errors.Is(err, daytona.ErrNotFound) {
				l.ledger.drop(ctx, &record)
				continue
			} else if err != nil {
				return daytona.SandboxPage{}, err
			}
		}
		if remote.State == daytona.StateDestroyed {
			l.ledger.drop(ctx, &record)
			continue
		}
		// ownRecords kept only records the viewer may still run.
		page.Sandboxes = append(page.Sandboxes, present(v, true, &record, remote))
	}
	return page, nil
}

// ownRecords returns the caller's bound records in the Daytona project, newest
// first, that the caller may still use.
func (l sandboxes) ownRecords(ctx context.Context, conn daytona.Connection, v viewer) ([]daytona.Record, error) {
	records := []daytona.Record{}
	if !v.ident.registered {
		return records, nil
	}
	for _, record := range v.state.InProject(conn.ProjectID) {
		if record.DaytonaID == "" || !record.OwnedBy(v.ident.email, v.ident.registeredAt) {
			continue
		}
		ok, err := l.access.mayRun(ctx, record)
		if err != nil {
			return nil, err
		}
		if ok {
			records = append(records, record)
		}
	}
	slices.SortFunc(records, func(a, b daytona.Record) int {
		if a.CreatedAt != b.CreatedAt {
			return cmp.Compare(b.CreatedAt, a.CreatedAt)
		}
		return strings.Compare(b.ID, a.ID)
	})
	return records, nil
}

// present builds the API's view of a sandbox for a viewer. Its actions are
// what the viewer may do now: none when operate is false, or for a sandbox
// this installation did not create, and no start or resume while sandboxes
// are disabled.
func present(v viewer, operate bool, record *daytona.Record, remote daytona.RemoteSandbox) daytona.Sandbox {
	managed := remote.Labels[daytona.LabelInstance] == v.state.InstanceID
	sandbox := daytona.Sandbox{
		ID:        remote.ID,
		Name:      remote.Name,
		State:     remote.State,
		Image:     remote.Image,
		CPU:       remote.CPU,
		MemoryGiB: float64(remote.MemoryMiB) / daytona.MiBPerGiB,
		DiskGiB:   float64(remote.DiskMiB) / daytona.MiBPerGiB,
		Region:    remote.Region,
		CreatedAt: remote.CreatedAt,
		UpdatedAt: remote.UpdatedAt,
		LastError: daytona.ReadableError(remote.Error, v.key),
		Actions:   []string{},
		Managed:   managed,
	}
	if record != nil {
		sandbox.OwnerEmail = record.OwnerEmail
		sandbox.ProjectID = record.ProjectID
		sandbox.ChatID = record.ChatID
		sandbox.Owned = v.ident.registered && record.OwnedBy(v.ident.email, v.ident.registeredAt)
		if sandbox.Name == "" {
			sandbox.Name = record.Name
		}
		if sandbox.CreatedAt == 0 {
			sandbox.CreatedAt = record.CreatedAt
		}
	}
	if sandbox.UpdatedAt == 0 {
		sandbox.UpdatedAt = sandbox.CreatedAt
	}
	if operate && managed {
		for _, action := range remote.State.Allows() {
			if v.state.Limits.Enabled || (action != daytona.ActionStart && action != daytona.ActionResume) {
				sandbox.Actions = append(sandbox.Actions, action)
			}
		}
	}
	return sandbox
}

// before reports whether record comes after the cursor in newest-first order.
func (c position) before(record daytona.Record) bool {
	if record.CreatedAt != c.createdAt {
		return record.CreatedAt < c.createdAt
	}
	return record.ID < c.id
}

// encodeCursor makes the opaque cursor that continues after record.
func encodeCursor(record daytona.Record) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(record.CreatedAt, 10) + ":" + record.ID))
}

// decodeCursor reads a cursor made by encodeCursor. An empty one is the start.
func decodeCursor(text string) (position, error) {
	if text == "" {
		return position{}, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(text)
	stamp, id, found := strings.Cut(string(raw), ":")
	createdAt, parseErr := strconv.ParseInt(stamp, 10, 64)
	if err != nil || !found || parseErr != nil || id == "" {
		return position{}, fmt.Errorf("%w: the cursor is not valid", daytona.ErrInvalid)
	}
	return position{set: true, createdAt: createdAt, id: id}, nil
}
