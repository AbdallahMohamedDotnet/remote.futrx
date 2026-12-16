package tests

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
	"github.com/futrx-com/remote.futrx.com/pkg/daytonatest"
)

// who lists the callers of the route matrix in the order of each row's
// answers: nobody signed in, a user with no permission, a user who can create
// but does not own the sandbox, a viewer, a manager, the owner, an
// administrator.
var who = []string{"", carol, bob, viewer, manager, alice, admin}

// TestRouteMatrix checks every route against every kind of caller, each in
// its own installation. The sandbox belongs to alice.
func TestRouteMatrix(t *testing.T) {
	json := func(e *env) any {
		return map[string]string{"apiUrl": e.daytona.URL, "apiKey": daytonatest.DefaultKey}
	}
	rows := []struct {
		name string
		send func(e *env, user string, s daytona.Sandbox) reply
		want []int
	}{
		{"status", func(e *env, u string, _ daytona.Sandbox) reply { return e.call(u, "GET", daytona.StatusRoute, nil) }, []int{401, 200, 200, 200, 200, 200, 200}},
		{"connection get", func(e *env, u string, _ daytona.Sandbox) reply { return e.call(u, "GET", daytona.ConnectionRoute, nil) }, []int{401, 403, 403, 403, 403, 403, 200}},
		{"connection put", func(e *env, u string, _ daytona.Sandbox) reply {
			return e.call(u, "PUT", daytona.ConnectionRoute, json(e))
		}, []int{401, 403, 403, 403, 403, 403, 200}},
		{"connection delete", func(e *env, u string, _ daytona.Sandbox) reply {
			return e.call(u, "DELETE", daytona.ConnectionRoute, nil)
		}, []int{401, 403, 403, 403, 403, 403, 204}},
		{"connection test", func(e *env, u string, _ daytona.Sandbox) reply {
			return e.call(u, "POST", daytona.ConnectionTestRoute, nil)
		}, []int{401, 403, 403, 403, 403, 403, 200}},
		{"limits get", func(e *env, u string, _ daytona.Sandbox) reply { return e.call(u, "GET", daytona.LimitsRoute, nil) }, []int{401, 403, 200, 403, 403, 200, 200}},
		{"limits put", func(e *env, u string, _ daytona.Sandbox) reply {
			limits := daytona.DefaultLimits()
			limits.Enabled = true
			return e.call(u, "PUT", daytona.LimitsRoute, limits)
		}, []int{401, 403, 403, 403, 403, 403, 200}},
		{"images", func(e *env, u string, _ daytona.Sandbox) reply { return e.call(u, "GET", daytona.ImagesRoute, nil) }, []int{401, 403, 200, 403, 403, 200, 200}},
		{"usage", func(e *env, u string, _ daytona.Sandbox) reply { return e.call(u, "GET", daytona.UsageRoute, nil) }, []int{401, 403, 403, 403, 403, 403, 200}},
		{"list mine", func(e *env, u string, _ daytona.Sandbox) reply { return e.call(u, "GET", daytona.SandboxesRoute, nil) }, []int{401, 200, 200, 200, 200, 200, 200}},
		{"list all", func(e *env, u string, _ daytona.Sandbox) reply {
			return e.call(u, "GET", daytona.SandboxesRoute+"?scope=all", nil)
		}, []int{401, 403, 403, 200, 200, 403, 200}},
		{"create", func(e *env, u string, _ daytona.Sandbox) reply { return e.create(u, "made-by-"+fmt.Sprint(len(u))) }, []int{401, 403, 201, 403, 403, 201, 201}},
		{"get", func(e *env, u string, s daytona.Sandbox) reply { return e.call(u, "GET", path(s.ID), nil) }, []int{401, 404, 404, 200, 200, 200, 200}},
		{"start", func(e *env, u string, s daytona.Sandbox) reply { return e.call(u, "POST", path(s.ID, "start"), nil) }, []int{401, 404, 404, 403, 409, 409, 409}},
		{"stop", func(e *env, u string, s daytona.Sandbox) reply { return e.call(u, "POST", path(s.ID, "stop"), nil) }, []int{401, 404, 404, 403, 200, 200, 200}},
		{"pause", func(e *env, u string, s daytona.Sandbox) reply { return e.call(u, "POST", path(s.ID, "pause"), nil) }, []int{401, 404, 404, 403, 200, 200, 200}},
		{"resume", func(e *env, u string, s daytona.Sandbox) reply { return e.call(u, "POST", path(s.ID, "resume"), nil) }, []int{401, 404, 404, 403, 409, 409, 409}},
		{"delete", func(e *env, u string, s daytona.Sandbox) reply { return e.call(u, "DELETE", path(s.ID), nil) }, []int{401, 404, 404, 403, 204, 204, 204}},
	}
	for _, row := range rows {
		for i, user := range who {
			t.Run(fmt.Sprintf("%s/%q", row.name, user), func(t *testing.T) {
				t.Parallel()
				e := newEnv(t)
				sandbox := e.made(alice, "owned")
				if got := row.send(e, user, sandbox); got.status != row.want[i] {
					t.Fatalf("status = %d, want %d (body %s)", got.status, row.want[i], got.body)
				}
			})
		}
	}
}

// A sandbox the caller may not know exists answers exactly as an unknown one
// does, and Daytona is never asked.
func TestHiddenSandboxIsIndistinguishableFromUnknown(t *testing.T) {
	e := newEnv(t)
	hidden := e.made(alice, "hidden")
	before := len(e.fake.Requests())

	unknown := e.call(carol, "GET", path("sbx_unknown"), nil).want(t, 404)
	for _, other := range []string{bob, carol} {
		got := e.call(other, "GET", path(hidden.ID), nil).want(t, 404)
		if !bytes.Equal(got.body, unknown.body) {
			t.Fatalf("hidden 404 body %q differs from unknown %q", got.body, unknown.body)
		}
		for _, action := range []string{"stop", "start", "pause", "resume"} {
			if post := e.call(other, "POST", path(hidden.ID, action), nil).want(t, 404); !bytes.Equal(post.body, unknown.body) {
				t.Fatalf("hidden %s body %q differs", action, post.body)
			}
		}
		e.call(other, "DELETE", path(hidden.ID), nil).want(t, 404)
	}
	e.call(carol, "GET", path("sbx_unknown"), nil).want(t, 404)
	if after := len(e.fake.Requests()); after != before {
		t.Fatalf("the fake received %d requests for sandboxes the callers may not know", after-before)
	}
}

// An ordinary owner sees what they may do with their own sandbox, in the
// list of their own and, when they may also view all, in the list of all.
func TestOwnerSeesTheirActions(t *testing.T) {
	e := newEnv(t, withLimits(func(l *daytona.Limits) { l.MaxSandboxesPerUser = 5 }))
	e.grant(alice, daytona.PermissionSandboxesView)
	own := e.made(alice, "own")
	other := e.made(bob, "other")
	want := []string{daytona.ActionStop, daytona.ActionPause, daytona.ActionDelete}

	var mine, all daytona.SandboxPage
	e.call(alice, "GET", daytona.SandboxesRoute, nil).want(t, 200).into(t, &mine)
	e.call(alice, "GET", daytona.SandboxesRoute+"?scope=all", nil).want(t, 200).into(t, &all)
	if len(mine.Sandboxes) != 1 || fmt.Sprint(mine.Sandboxes[0].Actions) != fmt.Sprint(want) {
		t.Fatalf("mine = %+v, want actions %v", mine.Sandboxes, want)
	}
	for _, sandbox := range all.Sandboxes {
		switch sandbox.ID {
		case own.ID:
			if fmt.Sprint(sandbox.Actions) != fmt.Sprint(want) || !sandbox.Owned {
				t.Fatalf("own sandbox in all = %+v", sandbox)
			}
		case other.ID:
			if len(sandbox.Actions) != 0 || sandbox.Owned {
				t.Fatalf("another's sandbox in all = %+v, want no actions", sandbox)
			}
		}
	}
	if len(all.Sandboxes) != 2 {
		t.Fatalf("all = %d sandboxes, want 2", len(all.Sandboxes))
	}
}

// A viewer sees every sandbox and can do nothing with any; a manager can do
// what the sandbox's state allows with every one.
func TestViewerSeesNoActionsAndManagerSeesAll(t *testing.T) {
	e := newEnv(t)
	e.made(alice, "one")
	e.made(bob, "two")
	for user, wantActions := range map[string]int{viewer: 0, manager: 3} {
		var page daytona.SandboxPage
		e.call(user, "GET", daytona.SandboxesRoute+"?scope=all", nil).want(t, 200).into(t, &page)
		if len(page.Sandboxes) != 2 {
			t.Fatalf("%s sees %d sandboxes, want 2", user, len(page.Sandboxes))
		}
		for _, sandbox := range page.Sandboxes {
			if len(sandbox.Actions) != wantActions {
				t.Fatalf("%s: actions = %v, want %d", user, sandbox.Actions, wantActions)
			}
			if sandbox.OwnerEmail == "" {
				t.Fatalf("%s: the owner is not shown", user)
			}
		}
	}
}

// An owner who loses the permission to create loses their sandboxes' lists
// and controls, and nothing is deleted in Daytona; getting it back returns
// them.
func TestOwnerLosingCreateLosesAccessNotSandboxes(t *testing.T) {
	e := newEnv(t)
	own := e.made(alice, "mine")
	e.revoke(alice, daytona.PermissionSandboxesCreate)
	mutations := e.mutations()

	e.call(alice, "GET", path(own.ID), nil).want(t, 404)
	e.call(alice, "POST", path(own.ID, "stop"), nil).want(t, 404)
	e.call(alice, "DELETE", path(own.ID), nil).want(t, 404)
	var page daytona.SandboxPage
	e.call(alice, "GET", daytona.SandboxesRoute, nil).want(t, 200).into(t, &page)
	if len(page.Sandboxes) != 0 {
		t.Fatalf("list = %+v, want none", page.Sandboxes)
	}
	e.create(alice, "again").want(t, 403)
	if e.mutations() != mutations || len(e.fake.Sandboxes()) != 1 || len(e.records()) != 1 {
		t.Fatalf("something was changed: %d mutations, %d remote, %d records", e.mutations()-mutations, len(e.fake.Sandboxes()), len(e.records()))
	}

	e.grant(alice, daytona.PermissionSandboxesCreate)
	e.call(alice, "GET", path(own.ID), nil).want(t, 200)
}

// A user who was removed and invited again does not inherit the sandboxes of
// the earlier registration. The sandboxes stay, count towards the total but
// not towards the new user's limit, and managers see whose they were.
func TestReinvitedUserDoesNotInheritSandboxes(t *testing.T) {
	e := newEnv(t, withLimits(func(l *daytona.Limits) { l.MaxSandboxesPerUser = 1; l.MaxSandboxes = 2 }))
	old := e.made(alice, "old")
	e.people.remove(alice)
	e.people.add(alice)
	mutations := e.mutations()

	e.call(alice, "GET", path(old.ID), nil).want(t, 404)
	e.call(alice, "DELETE", path(old.ID), nil).want(t, 404)
	var page daytona.SandboxPage
	e.call(alice, "GET", daytona.SandboxesRoute, nil).want(t, 200).into(t, &page)
	if len(page.Sandboxes) != 0 {
		t.Fatalf("the new registration sees %d sandboxes", len(page.Sandboxes))
	}
	fresh := e.made(alice, "new")
	e.create(bob, "bobs").want(t, 409)

	e.call(manager, "GET", path(old.ID), nil).want(t, 200).into(t, &old)
	if old.OwnerEmail != alice || old.Owned {
		t.Fatalf("manager sees %+v", old)
	}
	if got := e.mutations() - mutations; got != 1 {
		t.Fatalf("%d mutations since the re-invite, want only the one create", got)
	}
	e.call(alice, "GET", path(fresh.ID), nil).want(t, 200)
}

// Running a project's chats needs the permission on that project, the
// project must exist, and a denial removes the owner's access without
// deleting anything.
func TestProjectChatsPermission(t *testing.T) {
	e := newEnv(t)
	e.grantProject(carol, daytona.PermissionChatsRun, projectA)
	e.grantProject(carol, daytona.PermissionChatsRun, projectB)
	forProject := func(user, projectID string) reply {
		body := request("project-" + projectID)
		body["projectId"] = projectID
		return e.call(user, "POST", daytona.SandboxesRoute, body)
	}

	var made daytona.Sandbox
	forProject(carol, projectA).want(t, 201).into(t, &made)
	if made.ProjectID != projectA {
		t.Fatalf("project = %q", made.ProjectID)
	}
	e.create(carol, "outside-a-project").want(t, 403)
	forProject(bob, projectA).want(t, 403)
	forProject(carol, projectB).want(t, 400)
	forProject(carol, "not-hex!").want(t, 400)
	e.call(carol, "GET", path(made.ID), nil).want(t, 200)

	e.denyProject(carol, daytona.PermissionChatsRun, projectA)
	mutations := e.mutations()
	e.call(carol, "GET", path(made.ID), nil).want(t, 404)
	e.call(carol, "DELETE", path(made.ID), nil).want(t, 404)
	forProject(carol, projectA).want(t, 403)
	if e.mutations() != mutations || len(e.fake.Sandboxes()) != 1 {
		t.Fatal("a sandbox was changed after the project permission was denied")
	}
}

// A sandbox another installation made can be seen by those who may view it,
// with no actions, and never changed, by anyone.
func TestForeignSandboxIsReadOnly(t *testing.T) {
	e := newEnv(t)
	id := e.fake.Seed("foreign", map[string]string{daytona.LabelInstance: "another-installation"})
	var page daytona.SandboxPage
	e.call(admin, "GET", daytona.SandboxesRoute+"?scope=all", nil).want(t, 200).into(t, &page)
	if len(page.Sandboxes) != 1 || page.Sandboxes[0].Managed || len(page.Sandboxes[0].Actions) != 0 {
		t.Fatalf("all = %+v, want one unmanaged sandbox without actions", page.Sandboxes)
	}
	e.call(admin, "GET", path(id), nil).want(t, 200)
	mutations := e.mutations()
	for _, user := range []string{admin, manager, viewer} {
		want := 403
		for _, action := range []string{"start", "stop", "pause", "resume"} {
			e.call(user, "POST", path(id, action), nil).want(t, want)
		}
		e.call(user, "DELETE", path(id), nil).want(t, want)
	}
	e.call(alice, "GET", path(id), nil).want(t, 404)
	if e.mutations() != mutations {
		t.Fatalf("the fake received %d mutations for a foreign sandbox", e.mutations()-mutations)
	}
}

// A signed-in user whose session names another user than the request context
// is refused outright.
func TestCallerMustBeTheActor(t *testing.T) {
	e := newEnv(t)
	if _, err := e.svc.Get(e.ctx(alice), e.caller(bob), "sbx_x"); !isForbidden(err) {
		t.Fatalf("Get = %v, want forbidden", err)
	}
}
