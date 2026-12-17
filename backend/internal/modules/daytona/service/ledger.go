package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
)

// ledger changes the records of who owns which sandbox. Every change that
// follows a call to Daytona is written on a context that outlives the
// request, because the call has already happened and the record must say so.
type ledger struct {
	store Store
	now   func() time.Time
}

// reservation is the result of asking the ledger for room: a new record, or
// the record an earlier request with the same key left.
type reservation struct {
	record   daytona.Record
	existing bool
}

// newID returns a random 128-bit identifier in hex.
func newID() string {
	raw := make([]byte, 16)
	_, _ = rand.Read(raw)
	return hex.EncodeToString(raw)
}

// reserve adds a record to the ledger if sandboxes are enabled and the limits
// leave room, in one update so concurrent creates cannot exceed them. When a
// record with the same owner and key exists it is returned instead: the same
// request is a replay, another request is a conflict.
func (l ledger) reserve(ctx context.Context, conn daytona.Connection, ident identity, input daytona.CreateInput, spec daytona.Spec, key, id string) (reservation, error) {
	var got reservation
	err := l.store.UpdateState(ctx, func(state *daytona.State) error {
		got = reservation{}
		if !state.Limits.Enabled {
			return daytona.ErrDisabled
		}
		owned, total := 0, 0
		for _, record := range state.InProject(conn.ProjectID) {
			if record.OwnedBy(ident.email, ident.registeredAt) && record.IdempotencyKey == key {
				if record.ChatID != input.ChatID || record.RequestHash != input.Hash() {
					return daytona.ErrIdempotencyConflict
				}
				got = reservation{record: record, existing: true}
				return nil
			}
			// A lost binding response must not let another caller allocate
			// a second sandbox for this chat under their own key.
			if input.ChatID != "" && record.ChatID == input.ChatID {
				return daytona.ErrIdempotencyConflict
			}
			if record.DeletingAt != 0 {
				continue
			}
			total++
			if record.OwnedBy(ident.email, ident.registeredAt) {
				owned++
			}
		}
		switch {
		case owned >= state.Limits.MaxSandboxesPerUser:
			return fmt.Errorf("%w (%d)", daytona.ErrUserLimit, state.Limits.MaxSandboxesPerUser)
		case total >= state.Limits.MaxSandboxes:
			return fmt.Errorf("%w (%d)", daytona.ErrTotalLimit, state.Limits.MaxSandboxes)
		}
		got.record = daytona.Record{
			ID: id, DaytonaProjectID: conn.ProjectID,
			OwnerEmail: ident.email, OwnerRegisteredAt: ident.registeredAt,
			ChatID: input.ChatID, ProjectID: input.ProjectID, Name: input.Name,
			IdempotencyKey: key, RequestHash: input.Hash(),
			Spec: spec, CreatedAt: l.now().UnixMilli(),
		}
		state.Records = append(state.Records, got.record)
		return nil
	})
	return got, err
}

// current returns the record with this ID as the ledger holds it now.
func (l ledger) current(ctx context.Context, id string) (daytona.Record, bool, error) {
	state, err := l.store.State(ctx)
	if err != nil {
		return daytona.Record{}, false, err
	}
	for _, record := range state.Records {
		if record.ID == id {
			return record, true, nil
		}
	}
	return daytona.Record{}, false, nil
}

// bind records which Daytona sandbox a reservation became.
func (l ledger) bind(ctx context.Context, recordID, daytonaID string) error {
	return l.store.UpdateState(context.WithoutCancel(ctx), func(state *daytona.State) error {
		for i := range state.Records {
			if state.Records[i].ID != recordID {
				continue
			}
			if state.Records[i].DaytonaID != "" && state.Records[i].DaytonaID != daytonaID {
				return errors.New("the reservation is bound to another sandbox")
			}
			state.Records[i].DaytonaID = daytonaID
			return nil
		}
		return errors.New("the reservation is gone")
	})
}

// release removes a reservation that never became a sandbox. A failure is
// left for the next reconcile.
func (l ledger) release(ctx context.Context, recordID string) {
	_ = l.store.UpdateState(context.WithoutCancel(ctx), func(state *daytona.State) error {
		state.Records = slices.DeleteFunc(state.Records, func(r daytona.Record) bool {
			return r.ID == recordID && r.DaytonaID == ""
		})
		return nil
	})
}

// drop removes a record from the ledger, because Daytona no longer has its
// sandbox. A failure is left for the next reconcile.
func (l ledger) drop(ctx context.Context, record *daytona.Record) {
	if record == nil {
		return
	}
	_ = l.store.UpdateState(context.WithoutCancel(ctx), func(state *daytona.State) error {
		state.Records = slices.DeleteFunc(state.Records, func(r daytona.Record) bool {
			return r.ID == record.ID
		})
		return nil
	})
}

// markDeleting notes in the ledger when Daytona accepted a delete, so the
// sandbox stops counting towards the limits. A failure is left for the next
// reconcile.
func (l ledger) markDeleting(ctx context.Context, record *daytona.Record) {
	if record == nil {
		return
	}
	now := l.now().UnixMilli()
	_ = l.store.UpdateState(context.WithoutCancel(ctx), func(state *daytona.State) error {
		for i := range state.Records {
			if state.Records[i].ID == record.ID {
				state.Records[i].DeletingAt = now
			}
		}
		return nil
	})
}
