package tests

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona/integration/daytonaapi"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona/storage"
	"github.com/futrx-com/remote.futrx.com/pkg/daytonatest"
)

// dropCreates makes Daytona do each create it receives and then lose the
// answer, for more attempts than the SDK will ever make.
func dropCreates(e *env) {
	e.fake.Inject(daytonatest.Fault{Method: http.MethodPost, Path: "/sandboxes", Count: 1000, Mode: daytonatest.Drop})
}

// searches counts the label searches Daytona received.
func searches(e *env) int {
	count := 0
	for _, r := range e.fake.Requests() {
		if r.Path == "/sandboxes/search" {
			count++
		}
	}
	return count
}

// When the answer to a create is lost, the sandbox is found by its label and
// bound, and exactly one exists.
func TestLostAnswerIsFoundByLabel(t *testing.T) {
	e := newEnv(t)
	dropCreates(e)
	var made daytona.Sandbox
	e.create(alice, "lost", "Idempotency-Key", "lost-1").want(t, 201).into(t, &made)
	e.fake.ClearFaults()

	records := e.records()
	if len(records) != 1 || records[0].DaytonaID != made.ID || e.fake.Creates() != 1 || len(e.fake.Sandboxes()) != 1 {
		t.Fatalf("records %+v, %d creates, %d sandboxes", records, e.fake.Creates(), len(e.fake.Sandboxes()))
	}
	if searches(e) == 0 {
		t.Fatal("the sandbox was not looked for by label")
	}
}

// When the search lags and every attempt is lost, the caller is told so and
// the reservation stays; the retry under the same key finds the sandbox
// Daytona made.
func TestStaleSearchThenReplayWithTheSameKey(t *testing.T) {
	e := newEnv(t)
	e.fake.SetStaleSearch(true)
	dropCreates(e)
	got := e.create(alice, "lost", "Idempotency-Key", "lost-2").want(t, 502)
	if !strings.Contains(string(got.body), "Check the list of sandboxes before creating it again.") {
		t.Fatalf("body = %s", got.body)
	}
	e.fake.ClearFaults()
	if records := e.records(); len(records) != 1 || records[0].DaytonaID != "" || len(e.fake.Sandboxes()) != 1 {
		t.Fatalf("records %+v, %d sandboxes, want one unbound reservation and one sandbox", records, len(e.fake.Sandboxes()))
	}

	var made daytona.Sandbox
	e.create(alice, "lost", "Idempotency-Key", "lost-2").want(t, 201).into(t, &made)
	if records := e.records(); len(records) != 1 || records[0].DaytonaID != made.ID || e.fake.Creates() != 1 || len(e.fake.Sandboxes()) != 1 {
		t.Fatalf("records %+v, %d creates, %d sandboxes", records, e.fake.Creates(), len(e.fake.Sandboxes()))
	}
}

// A refusal of the second attempt says nothing about the first, whose answer
// was lost, so the reservation is kept and the caller is told it is unsettled.
func TestRefusedSecondAttemptKeepsTheReservation(t *testing.T) {
	script := &scripted{}
	script.create = func(n int, real func() (daytona.RemoteSandbox, error)) (daytona.RemoteSandbox, error) {
		switch n {
		case 1:
			_, _ = real()
			return daytona.RemoteSandbox{}, remoteFailure(daytona.ErrRemoteUncertain)
		case 2:
			return daytona.RemoteSandbox{}, remoteFailure(daytona.ErrRemoteRateLimit)
		}
		return real()
	}
	e := newEnv(t, withScript(script))
	e.fake.SetStaleSearch(true)

	e.create(alice, "second", "Idempotency-Key", "k").want(t, 502)
	if records := e.records(); len(records) != 1 || records[0].DaytonaID != "" {
		t.Fatalf("records = %+v, want the reservation kept", records)
	}
	if len(e.fake.Sandboxes()) != 1 {
		t.Fatalf("Daytona holds %d sandboxes, want the one whose answer was lost", len(e.fake.Sandboxes()))
	}
	var made daytona.Sandbox
	e.create(alice, "second", "Idempotency-Key", "k").want(t, 201).into(t, &made)
	if records := e.records(); len(records) != 1 || records[0].DaytonaID != made.ID || e.fake.Creates() != 1 {
		t.Fatalf("records %+v, %d creates", records, e.fake.Creates())
	}
}

// Replaying an unbound reservation is never a first attempt: a refusal then
// does not release it either.
func TestRefusedReplayKeepsTheReservation(t *testing.T) {
	script := &scripted{}
	script.create = func(n int, real func() (daytona.RemoteSandbox, error)) (daytona.RemoteSandbox, error) {
		switch n {
		case 1:
			_, _ = real()
			return daytona.RemoteSandbox{}, remoteFailure(daytona.ErrRemoteUncertain)
		case 2:
			return daytona.RemoteSandbox{}, remoteFailure(daytona.ErrRemoteUncertain)
		case 3:
			return daytona.RemoteSandbox{}, remoteFailure(daytona.ErrRemoteConflict)
		}
		return real()
	}
	e := newEnv(t, withScript(script))
	e.fake.SetStaleSearch(true)

	e.create(alice, "replayed", "Idempotency-Key", "k").want(t, 502)
	e.create(alice, "replayed", "Idempotency-Key", "k").want(t, 502)
	if records := e.records(); len(records) != 1 || records[0].DaytonaID != "" {
		t.Fatalf("records = %+v, want the reservation kept after a refused replay", records)
	}
	e.create(alice, "replayed", "Idempotency-Key", "k").want(t, 201)
	if len(e.fake.Sandboxes()) != 1 || e.fake.Creates() != 1 {
		t.Fatalf("%d sandboxes, %d creates", len(e.fake.Sandboxes()), e.fake.Creates())
	}
}

// A refusal of the very first create proves nothing was made: the room is
// released and the cause is shown.
func TestRefusedFirstAttemptReleasesTheReservation(t *testing.T) {
	script := &scripted{create: func(int, func() (daytona.RemoteSandbox, error)) (daytona.RemoteSandbox, error) {
		return daytona.RemoteSandbox{}, remoteFailure(daytona.ErrRemoteRateLimit)
	}}
	e := newEnv(t, withScript(script), withLimits(func(l *daytona.Limits) { l.MaxSandboxesPerUser = 1 }))
	e.create(alice, "refused").want(t, 502)
	if len(e.records()) != 0 {
		t.Fatalf("records = %+v, want none", e.records())
	}
	script.create = nil
	e.create(alice, "accepted").want(t, 201)
}

// A new service over the same folder settles a reservation the old one left
// before it could bind the answer: the sandbox is found by label.
func TestNewServiceRecoversAnUnboundReservation(t *testing.T) {
	e := newEnv(t)
	e.fake.SetStaleSearch(true)
	dropCreates(e)
	e.create(alice, "crash", "Idempotency-Key", "crash").want(t, 502)
	e.fake.ClearFaults()
	e.fake.Reindex()

	store, err := storage.New(e.dir)
	if err != nil {
		t.Fatal(err)
	}
	restarted := service.New(store, daytonaapi.New(), e.people, projectList{projectA: true},
		service.WithAuthorizer(e.perms), service.WithClock(e.clock.now))
	if err := note(restarted.Reconcile(e.ctx(admin))); err != nil {
		t.Fatal(err)
	}
	sandboxes := e.fake.Sandboxes()
	if records := e.records(); len(records) != 1 || len(sandboxes) != 1 || records[0].DaytonaID != sandboxes[0].ID {
		t.Fatalf("records %+v, sandboxes %+v", records, sandboxes)
	}
	page, err := restarted.List(e.ctx(alice), e.caller(alice), daytona.ScopeMine, "", 0)
	if err != nil || len(page.Sandboxes) != 1 {
		t.Fatalf("List = %+v, %v", page, err)
	}
}

// A request that is cancelled while Daytona is making the sandbox still binds
// it, and a delete cancelled while Daytona is accepting it still marks the
// record, because the ledger writes do not depend on the request.
func TestCancelledRequestsStillRecordWhatHappened(t *testing.T) {
	e := newEnv(t)
	cancelSoon := func(cancel context.CancelFunc) { time.AfterFunc(100*time.Millisecond, cancel) }

	e.fake.Inject(daytonatest.Fault{Method: http.MethodPost, Path: "/sandboxes", Mode: daytonatest.Delay, Wait: 400 * time.Millisecond})
	ctx, cancel := context.WithCancel(e.ctx(alice))
	cancelSoon(cancel)
	made, err := e.svc.Create(ctx, e.caller(alice), daytona.CreateInput{Name: "cancelled", CPU: 1, MemoryGiB: 1, DiskGiB: 1}, "")
	if err != nil {
		t.Fatalf("Create = %v", err)
	}
	if records := e.records(); len(records) != 1 || records[0].DaytonaID != made.ID {
		t.Fatalf("records = %+v, want the sandbox bound", records)
	}

	e.fake.Inject(daytonatest.Fault{Method: http.MethodDelete, Path: "/sandboxes/*", Mode: daytonatest.Delay, Wait: 400 * time.Millisecond})
	ctx, cancel = context.WithCancel(e.ctx(alice))
	cancelSoon(cancel)
	if err := e.svc.Delete(ctx, e.caller(alice), made.ID); err != nil {
		t.Fatalf("Delete = %v", err)
	}
	if records := e.records(); len(records) != 1 || records[0].DeletingAt == 0 {
		t.Fatalf("records = %+v, want the delete marked", records)
	}
	if n := len(e.fake.Sandboxes()); n != 0 {
		t.Fatalf("Daytona holds %d sandboxes, want none", n)
	}
}

// contextStore records, for every change to the ledger made after Daytona has
// accepted a create, whether the context it was given had a deadline or was
// cancelled.
type contextStore struct {
	service.Store
	mu       sync.Mutex
	accepted func() bool
	checked  int
	bad      []string
}

// UpdateState records the state of ctx, then makes the change.
func (c *contextStore) UpdateState(ctx context.Context, change func(*daytona.State) error) error {
	if c.accepted() {
		c.mu.Lock()
		c.checked++
		if _, has := ctx.Deadline(); has {
			c.bad = append(c.bad, "deadline")
		}
		if ctx.Err() != nil {
			c.bad = append(c.bad, "cancelled")
		}
		c.mu.Unlock()
	}
	return c.Store.UpdateState(ctx, change)
}

// Ledger writes after Daytona has accepted a create ignore the request's
// deadline and cancellation, so a created sandbox is always bound.
func TestCreateBindsWithoutTheRequestContext(t *testing.T) {
	spy := &contextStore{}
	var e *env
	spy.accepted = func() bool { return e != nil && e.fake.Creates() > 0 }
	e = newEnv(t, withStore(func(store service.Store) service.Store { spy.Store = store; return spy }))

	e.fake.Inject(daytonatest.Fault{Method: http.MethodPost, Path: "/sandboxes", Mode: daytonatest.Delay, Wait: 400 * time.Millisecond})
	ctx, cancel := context.WithCancel(e.ctx(alice))
	time.AfterFunc(100*time.Millisecond, cancel)
	if _, err := e.svc.Create(ctx, e.caller(alice), daytona.CreateInput{Name: "bound", CPU: 1, MemoryGiB: 1, DiskGiB: 1}, ""); err != nil {
		t.Fatalf("Create = %v", err)
	}
	spy.mu.Lock()
	defer spy.mu.Unlock()
	if spy.checked == 0 {
		t.Fatal("no ledger change was made after Daytona accepted the create")
	}
	if len(spy.bad) != 0 {
		t.Fatalf("ledger writes after the create used a context that was %v", spy.bad)
	}
}
