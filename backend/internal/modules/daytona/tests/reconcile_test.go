package tests

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
	"github.com/futrx-com/remote.futrx.com/pkg/daytonatest"
)

// reconcile runs one pass as the background worker does.
func reconcile(t *testing.T, e *env) {
	t.Helper()
	if err := note(e.svc.Reconcile(context.Background())); err != nil {
		t.Fatalf("Reconcile = %v", err)
	}
}

// A record whose sandbox Daytona says is gone is dropped, and one whose
// sandbox it still has is kept.
func TestReconcileDropsOnlyWhatDaytonaSaysIsGone(t *testing.T) {
	e := newEnv(t)
	kept := e.made(alice, "kept")
	gone := e.made(bob, "gone")
	e.fake.Remove(gone.ID)
	reconcile(t, e)
	records := e.records()
	if len(records) != 1 || records[0].DaytonaID != kept.ID {
		t.Fatalf("records = %+v, want only the sandbox that still exists", records)
	}
}

// A search that fails part way changes nothing, even though a sandbox is gone.
func TestReconcileChangesNothingWhenTheSearchFails(t *testing.T) {
	e := newEnv(t)
	e.made(alice, "one")
	gone := e.made(bob, "gone")
	e.fake.Remove(gone.ID)
	e.fake.Inject(daytonatest.Fault{Method: http.MethodGet, Path: "/sandboxes/search", Count: 1000, Status: 500})
	if err := e.svc.Reconcile(context.Background()); err == nil {
		t.Fatal("Reconcile succeeded with a failing search")
	}
	e.fake.ClearFaults()
	if n := len(e.records()); n != 2 {
		t.Fatalf("%d records, want both kept", n)
	}
}

// A search that does not show a sandbox yet does not drop its record.
func TestReconcileDoesNotDropWhatTheSearchHasNotIndexed(t *testing.T) {
	e := newEnv(t)
	e.fake.SetStaleSearch(true)
	made := e.made(alice, "lagging")
	reconcile(t, e)
	records := e.records()
	if len(records) != 1 || records[0].DaytonaID != made.ID {
		t.Fatalf("records = %+v", records)
	}
}

// A reservation that never produced a sandbox is released after ten minutes,
// not before.
func TestReconcileReleasesOldUnboundReservations(t *testing.T) {
	script := &scripted{create: func(int, func() (daytona.RemoteSandbox, error)) (daytona.RemoteSandbox, error) {
		return daytona.RemoteSandbox{}, remoteFailure(daytona.ErrRemoteUncertain)
	}}
	e := newEnv(t, withScript(script))
	e.create(alice, "never").want(t, 502)
	if len(e.records()) != 1 {
		t.Fatalf("records = %+v, want the reservation", e.records())
	}
	e.clock.advance(9 * time.Minute)
	reconcile(t, e)
	if len(e.records()) != 1 {
		t.Fatal("the reservation was released too soon")
	}
	e.clock.advance(2 * time.Minute)
	reconcile(t, e)
	if len(e.records()) != 0 {
		t.Fatalf("records = %+v, want the reservation released", e.records())
	}
}

// A sandbox of this installation with no record is adopted: it counts towards
// the total and has no owner.
func TestReconcileAdoptsUnrecordedSandboxes(t *testing.T) {
	e := newEnv(t, withLimits(func(l *daytona.Limits) { l.MaxSandboxes = 1; l.MaxSandboxesPerUser = 1 }))
	e.fake.Seed("orphan", map[string]string{daytona.LabelInstance: e.state().InstanceID})
	e.fake.Seed("foreign", map[string]string{daytona.LabelInstance: "another"})
	reconcile(t, e)
	records := e.records()
	if len(records) != 1 || records[0].OwnerEmail != "" || records[0].Name != "orphan" {
		t.Fatalf("records = %+v, want the orphan adopted and the foreign one left", records)
	}
	e.create(alice, "no-room").want(t, 409)
}

// Records of another Daytona project are ignored and kept: not listed, not
// counted, not dropped, and back in force when the connection returns.
func TestRecordsOfAnotherProjectAreKeptAndIgnored(t *testing.T) {
	e := newEnv(t, withLimits(func(l *daytona.Limits) { l.MaxSandboxesPerUser = 1 }))
	made := e.made(alice, "first-project")
	other := daytonatest.New(daytonatest.Options{Key: "second_key_for_tests_only", ProjectID: "11111111-2222-3333-4444-555555555555"})
	second := newServer(t, other)
	evidence.secret("second_key_for_tests_only")
	e.call(admin, "PUT", daytona.ConnectionRoute, map[string]string{"apiUrl": second.URL, "apiKey": "second_key_for_tests_only"}).want(t, 200)

	reconcile(t, e)
	e.call(alice, "GET", path(made.ID), nil).want(t, 404)
	var page daytona.SandboxPage
	e.call(alice, "GET", daytona.SandboxesRoute, nil).want(t, 200).into(t, &page)
	if len(page.Sandboxes) != 0 {
		t.Fatalf("list = %+v, want none from the other project", page.Sandboxes)
	}
	e.create(alice, "second-project").want(t, 201)
	if n := len(e.records()); n != 2 {
		t.Fatalf("%d records, want the first project's kept", n)
	}

	e.call(admin, "PUT", daytona.ConnectionRoute, map[string]string{"apiUrl": e.daytona.URL, "apiKey": daytonatest.DefaultKey}).want(t, 200)
	e.call(alice, "GET", path(made.ID), nil).want(t, 200)
}

// A record marked as deleting that Daytona still has running counts again
// once the grace period has passed, and not before.
func TestReconcileRevivesADeleteThatDidNotHappen(t *testing.T) {
	e := newEnv(t)
	made := e.made(alice, "stubborn")
	err := e.store.UpdateState(context.Background(), func(state *daytona.State) error {
		state.Records[0].DeletingAt = e.clock.now().UnixMilli()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	reconcile(t, e)
	if e.records()[0].DeletingAt == 0 {
		t.Fatal("the delete mark was cleared inside the grace period")
	}
	e.clock.advance(6 * time.Minute)
	reconcile(t, e)
	if records := e.records(); len(records) != 1 || records[0].DeletingAt != 0 || records[0].DaytonaID != made.ID {
		t.Fatalf("records = %+v, want the sandbox counting again", records)
	}
}

// A user at their limit cannot make Remote search Daytona again and again:
// refused creates reconcile once, then not until a pass is old enough.
func TestLimitRefusalsDoNotHammerDaytona(t *testing.T) {
	e := newEnv(t, withLimits(func(l *daytona.Limits) { l.MaxSandboxesPerUser = 1 }))
	e.made(alice, "only")
	for i := 0; i < 10; i++ {
		e.create(alice, "refused").want(t, 409)
	}
	if n := searches(e); n != 1 {
		t.Fatalf("%d searches after ten refusals, want one pass", n)
	}
	e.clock.advance(20 * time.Second)
	e.create(alice, "refused").want(t, 409)
	if n := searches(e); n != 2 {
		t.Fatalf("%d searches after waiting, want a second pass", n)
	}
}

// A refused create does not wait behind a long pass beyond its own deadline.
func TestOnDemandReconcileHonoursTheRequestContext(t *testing.T) {
	e := newEnv(t, withLimits(func(l *daytona.Limits) { l.MaxSandboxesPerUser = 1 }))
	e.made(alice, "only")
	e.fake.Inject(daytonatest.Fault{Method: http.MethodGet, Path: "/sandboxes/search", Mode: daytonatest.Delay, Wait: 1500 * time.Millisecond})
	running := make(chan struct{})
	go func() {
		defer close(running)
		_ = e.svc.Reconcile(context.Background())
	}()
	time.Sleep(200 * time.Millisecond)

	ctx, cancel := context.WithTimeout(e.ctx(alice), 150*time.Millisecond)
	defer cancel()
	started := time.Now()
	_, err := e.svc.Create(ctx, e.caller(alice), daytona.CreateInput{Name: "waits", CPU: 1, MemoryGiB: 1, DiskGiB: 1}, "")
	if err == nil {
		t.Fatal("Create succeeded at the limit")
	}
	if took := time.Since(started); took > 800*time.Millisecond {
		t.Fatalf("Create waited %v behind the running pass", took)
	}
	<-running
}
