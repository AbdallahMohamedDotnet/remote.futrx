package service

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
)

// reconciler makes the ledger agree with Daytona. One pass runs at a time.
type reconciler struct {
	store   Store
	remote  Remote
	flights *flights
	now     func() time.Time
	// slot holds the running pass. A caller that cannot get it waits, until
	// its context ends.
	slot chan struct{}
	// finished is when the last pass ended. Only the holder of slot touches
	// it.
	finished time.Time
}

// newReconciler returns a reconciler that has not run.
func newReconciler(store Store, remote Remote, flights *flights, now func() time.Time) *reconciler {
	return &reconciler{store: store, remote: remote, flights: flights, now: now, slot: make(chan struct{}, 1)}
}

// loop reconciles every few minutes until ctx ends. It does nothing while no
// connection is saved.
func (r *reconciler) loop(ctx context.Context, installed func(context.Context, string) bool) {
	ticker := time.NewTicker(daytona.ReconcileInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if installed == nil || !installed(ctx, "") {
				continue
			}
			if err := r.reconcile(ctx); err != nil && ctx.Err() == nil {
				slog.Warn("daytona reconcile failed", "error", err.Error())
			}
		}
	}
}

// reconcile runs a pass for the saved connection, if there is one.
func (r *reconciler) reconcile(ctx context.Context) error {
	conn, configured, err := r.store.Connection(ctx)
	if err != nil || !configured {
		return err
	}
	return r.run(ctx, conn, false)
}

// onDemand runs a pass because a create was refused at a limit, in case
// records of sandboxes deleted in Daytona hold the room. It does nothing when
// a pass ended a moment ago, so a user at their limit cannot make Remote
// search Daytona over and over.
func (r *reconciler) onDemand(ctx context.Context, conn daytona.Connection) error {
	return r.run(ctx, conn, true)
}

// run waits for its turn and runs one pass with a deadline. A recent pass
// makes a throttled run do nothing.
func (r *reconciler) run(ctx context.Context, conn daytona.Connection, throttled bool) error {
	select {
	case r.slot <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-r.slot }()
	if throttled && r.now().Sub(r.finished) < daytona.ReconcileMinInterval {
		return nil
	}
	passCtx, cancel := context.WithTimeout(ctx, daytona.ReconcileTimeout)
	defer cancel()
	defer func() { r.finished = r.now() }()
	return r.pass(passCtx, conn)
}

// pass binds reservations whose sandbox exists, drops records whose sandbox
// Daytona says is gone, releases reservations that never produced a sandbox,
// and adopts sandboxes of this installation that have no record. Nothing is
// decided from a search that failed or was cut short: a record is dropped
// only after Daytona itself says its sandbox does not exist.
func (r *reconciler) pass(ctx context.Context, conn daytona.Connection) error {
	state, err := r.store.State(ctx)
	if err != nil {
		return err
	}
	found, err := r.searchAll(ctx, conn, state.InstanceID)
	if err != nil {
		return err
	}
	byID := make(map[string]daytona.RemoteSandbox, len(found))
	byRequest := make(map[string]daytona.RemoteSandbox, len(found))
	for _, remote := range found {
		byID[remote.ID] = remote
		if request := remote.Labels[daytona.LabelRequest]; request != "" {
			byRequest[request] = remote
		}
	}
	gone, revived, err := r.checkRecords(ctx, conn, state, byID)
	if err != nil {
		return err
	}
	now := r.now()
	return r.store.UpdateState(ctx, func(state *daytona.State) error {
		known := map[string]bool{}
		kept := state.Records[:0]
		for _, record := range state.Records {
			if record.DaytonaProjectID != conn.ProjectID {
				kept = append(kept, record)
				continue
			}
			switch {
			case record.DaytonaID == "":
				if remote, ok := byRequest[record.ID]; ok && remote.State != daytona.StateDestroyed {
					record.DaytonaID = remote.ID
				} else if !r.flights.busy(record.ID) && now.Sub(time.UnixMilli(record.CreatedAt)) > daytona.UnboundReleaseAge {
					continue
				}
			case gone[record.ID] == record.DaytonaID:
				continue
			case revived[record.ID]:
				record.DeletingAt = 0
			}
			if record.DaytonaID != "" {
				known[record.DaytonaID] = true
			}
			kept = append(kept, record)
		}
		state.Records = kept
		for _, remote := range found {
			if !known[remote.ID] && remote.State != daytona.StateDestroyed {
				state.Records = append(state.Records, daytona.Record{
					ID: newID(), DaytonaID: remote.ID, DaytonaProjectID: conn.ProjectID,
					Name: remote.Name, Spec: specOf(remote), CreatedAt: remote.CreatedAt,
				})
			}
		}
		return nil
	})
}

// searchAll reads every sandbox of this installation from Daytona. A page
// limit that is reached counts as a failure, so a partial answer is never
// used.
func (r *reconciler) searchAll(ctx context.Context, conn daytona.Connection, instanceID string) ([]daytona.RemoteSandbox, error) {
	var all []daytona.RemoteSandbox
	cursor := ""
	for range daytona.MaxReconcilePages {
		page, err := r.remote.Search(ctx, conn, daytona.RemoteSearch{
			Labels: map[string]string{daytona.LabelInstance: instanceID},
			Limit:  daytona.ReconcilePageSize,
			Cursor: cursor,
		})
		if err != nil {
			return nil, err
		}
		all = append(all, page.Sandboxes...)
		if page.NextCursor == "" {
			return all, nil
		}
		cursor = page.NextCursor
	}
	return nil, daytona.ErrRemoteUnavailable
}

// checkRecords reads, one by one, the sandboxes of the current Daytona
// project's records that the search did not show, and those marked as being
// deleted. gone maps a record to the Daytona sandbox Daytona says no longer
// exists; revived holds records whose delete did not happen, so they count
// again. A failed read stops the pass without changing anything.
func (r *reconciler) checkRecords(ctx context.Context, conn daytona.Connection, state daytona.State, found map[string]daytona.RemoteSandbox) (gone map[string]string, revived map[string]bool, err error) {
	gone, revived = map[string]string{}, map[string]bool{}
	now := r.now()
	for _, record := range state.InProject(conn.ProjectID) {
		if record.DaytonaID == "" {
			continue
		}
		_, listed := found[record.DaytonaID]
		pending := record.DeletingAt != 0
		if listed && !pending {
			continue
		}
		remote, getErr := r.remote.Get(ctx, conn, record.DaytonaID)
		switch {
		case errors.Is(getErr, daytona.ErrNotFound), getErr == nil && remote.State == daytona.StateDestroyed:
			gone[record.ID] = record.DaytonaID
		case getErr != nil:
			return nil, nil, getErr
		case pending && remote.State != daytona.StateDestroying && now.Sub(time.UnixMilli(record.DeletingAt)) > daytona.DeleteGrace:
			revived[record.ID] = true
		}
	}
	return gone, revived, nil
}

// specOf describes an existing sandbox as the spec it would have been
// created with, for a record adopted without one.
func specOf(remote daytona.RemoteSandbox) daytona.Spec {
	return daytona.Spec{
		Image:     remote.Image,
		CPU:       remote.CPU,
		MemoryGiB: int(remote.MemoryMiB / daytona.MiBPerGiB),
		DiskGiB:   int(remote.DiskMiB / daytona.MiBPerGiB),
	}
}
