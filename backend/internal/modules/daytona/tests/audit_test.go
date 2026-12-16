package tests

import (
	"net/http"
	"strings"
	"testing"

	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
	"github.com/futrx-com/remote.futrx.com/pkg/daytonatest"
)

// Every attempted change is recorded exactly once, whatever stopped it:
// success, a failure while reading the sandbox, a refusal, an unknown
// sandbox, or a state that does not allow it.
func TestEveryAttemptedMutationIsRecordedOnce(t *testing.T) {
	e := newEnv(t)
	own := e.made(alice, "audited")
	cases := []struct {
		name   string
		user   string
		action string
		id     string
		fault  bool
		status int
		ok     bool
	}{
		{"success", alice, "stop", own.ID, false, 200, true},
		{"read fails", alice, "pause", own.ID, true, 502, false},
		{"refused", viewer, "start", own.ID, false, 403, false},
		{"hidden", bob, "start", own.ID, false, 404, false},
		{"wrong state", alice, "pause", own.ID, false, 409, false},
		{"unknown", alice, "stop", "sbx_unknown", false, 404, false},
	}
	for _, c := range cases {
		before := len(e.audit.of("daytona.sandbox." + c.action))
		if c.fault {
			e.fake.Inject(daytonatest.Fault{Method: http.MethodGet, Path: "/sandboxes/*", Count: 1000, Status: 502})
		}
		e.call(c.user, "POST", path(c.id, c.action), nil).want(t, c.status)
		e.fake.ClearFaults()
		entries := e.audit.of("daytona.sandbox." + c.action)
		if len(entries) != before+1 {
			t.Fatalf("%s: %d entries, want exactly one more than %d", c.name, len(entries), before)
		}
		last := entries[len(entries)-1]
		if last.OK != c.ok || last.Actor.Email != c.user || last.Target.Type != coreaudit.TargetDaytonaSandbox {
			t.Fatalf("%s: entry = %+v", c.name, last)
		}
	}
	e.call(alice, "DELETE", path("sbx_unknown"), nil).want(t, 404)
	if n := len(e.audit.of(coreaudit.ActionDaytonaSandboxDelete)); n != 1 {
		t.Fatalf("%d delete entries, want 1", n)
	}
}

// A refused read of the connection or the limits is recorded as a view, not
// as an update.
func TestRefusedReadsAreRecordedAsViews(t *testing.T) {
	e := newEnv(t)
	e.call(carol, "GET", daytona.ConnectionRoute, nil).want(t, 403)
	e.call(carol, "GET", daytona.LimitsRoute, nil).want(t, 403)
	e.call(carol, "PUT", daytona.LimitsRoute, daytona.DefaultLimits()).want(t, 403)
	for action, want := range map[string]int{
		coreaudit.ActionDaytonaConnectionView: 1, coreaudit.ActionDaytonaLimitsView: 1,
		coreaudit.ActionDaytonaLimitsUpdate:     1 + 1, // the admin's own change when the env was set up
		coreaudit.ActionDaytonaConnectionUpdate: 1,
	} {
		entries := e.audit.of(action)
		if len(entries) != want {
			t.Fatalf("%s: %d entries, want %d", action, len(entries), want)
		}
	}
	if entry := e.audit.of(coreaudit.ActionDaytonaConnectionView)[0]; entry.OK || entry.Actor.Email != carol {
		t.Fatalf("entry = %+v", entry)
	}
}

// An identifier that cannot be a sandbox's is caller text of any length, so
// it is not recorded.
func TestInvalidIdentifiersAreNotRecorded(t *testing.T) {
	e := newEnv(t)
	long := strings.Repeat("x", 300)
	e.call(carol, "GET", path(long), nil).want(t, 404)
	e.call(carol, "POST", path("has%20space", "stop"), nil).want(t, 404)
	e.call(alice, "DELETE", path(long), nil).want(t, 404)
	for _, entry := range e.audit.all() {
		if strings.HasPrefix(entry.Action, "daytona.sandbox.") && entry.Action != coreaudit.ActionDaytonaSandboxCreate {
			if entry.Target.ID != "" {
				t.Fatalf("entry %s recorded the id %q", entry.Action, entry.Target.ID)
			}
		}
	}
	if n := len(e.audit.of(coreaudit.ActionDaytonaSandboxView)); n != 1 {
		t.Fatalf("%d view entries, want the one refused read", n)
	}
}

// Changes and refusals of the module are in the log with the project when one
// is known, and with safe text only.
func TestAuditEntriesCarryTheProjectAndSafeText(t *testing.T) {
	e := newEnv(t)
	e.grantProject(carol, daytona.PermissionChatsRun, projectA)
	body := request("with-project")
	body["projectId"] = projectA
	e.call(carol, "POST", daytona.SandboxesRoute, body).want(t, 201)
	entries := e.audit.of(coreaudit.ActionDaytonaSandboxCreate)
	if len(entries) != 1 || entries[0].ProjectID != projectA || !entries[0].OK || entries[0].Target.Name != "with-project" {
		t.Fatalf("entries = %+v", entries)
	}
	e.fake.SetKey("rotated")
	e.create(alice, "refused-by-daytona").want(t, 502)
	for _, entry := range e.audit.of(coreaudit.ActionDaytonaSandboxCreate) {
		if !entry.OK && !strings.HasPrefix(entry.Error, "Daytona refused the stored API key") {
			t.Fatalf("entry error = %q", entry.Error)
		}
	}
}
