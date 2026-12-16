package tests

import (
	"bytes"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
)

// results counts how many answers each status got.
func results(replies []reply) map[int]int {
	counts := map[int]int{}
	for _, r := range replies {
		counts[r.status]++
	}
	return counts
}

// together runs count calls at once and returns their answers.
func together(count int, call func(i int) reply) []reply {
	replies := make([]reply, count)
	var group sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < count; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			<-start
			replies[i] = call(i)
		}()
	}
	close(start)
	group.Wait()
	return replies
}

// Fifty creates at once by one user succeed exactly up to their limit, in
// the ledger and in Daytona.
func TestConcurrentCreatesRespectThePerUserLimit(t *testing.T) {
	e := newEnv(t, withLimits(func(l *daytona.Limits) { l.MaxSandboxesPerUser = 3 }))
	replies := together(50, func(i int) reply { return e.create(alice, fmt.Sprintf("race-%d", i)) })
	if counts := results(replies); counts[201] != 3 || counts[409] != 47 {
		t.Fatalf("statuses = %v, want 3 created and 47 refused", counts)
	}
	if n := len(e.records()); n != 3 {
		t.Fatalf("%d records, want 3", n)
	}
	if n, creates := len(e.fake.Sandboxes()), e.fake.Creates(); n != 3 || creates != 3 {
		t.Fatalf("Daytona holds %d sandboxes after %d creates, want 3", n, creates)
	}
}

// Fifty creates at once by two users succeed exactly up to the total.
func TestConcurrentCreatesRespectTheTotalLimit(t *testing.T) {
	e := newEnv(t, withLimits(func(l *daytona.Limits) { l.MaxSandboxesPerUser = 100; l.MaxSandboxes = 7 }))
	replies := together(50, func(i int) reply {
		user := alice
		if i%2 == 1 {
			user = bob
		}
		return e.create(user, fmt.Sprintf("race-%d", i))
	})
	if counts := results(replies); counts[201] != 7 || counts[409] != 43 {
		t.Fatalf("statuses = %v, want 7 created and 43 refused", counts)
	}
	if n := len(e.records()); n != 7 {
		t.Fatalf("%d records, want 7", n)
	}
	if n, creates := len(e.fake.Sandboxes()), e.fake.Creates(); n != 7 || creates != 7 {
		t.Fatalf("Daytona holds %d sandboxes after %d creates, want 7", n, creates)
	}
}

// Twenty creates at once under one key make one sandbox. Every caller either
// gets it or is told the create is still running.
func TestConcurrentCreatesWithOneKeyMakeOneSandbox(t *testing.T) {
	e := newEnv(t)
	replies := together(20, func(int) reply { return e.create(alice, "same", "Idempotency-Key", "one-key") })
	counts := results(replies)
	if counts[201] < 1 || counts[201]+counts[409] != 20 {
		t.Fatalf("statuses = %v, want only 201 and 409", counts)
	}
	seen := map[string]bool{}
	for _, r := range replies {
		if r.status == 201 {
			var sandbox daytona.Sandbox
			r.into(t, &sandbox)
			seen[sandbox.ID] = true
		}
	}
	if len(seen) != 1 || len(e.records()) != 1 || len(e.fake.Sandboxes()) != 1 || e.fake.Creates() != 1 {
		t.Fatalf("%d ids, %d records, %d sandboxes, %d creates; want one of each", len(seen), len(e.records()), len(e.fake.Sandboxes()), e.fake.Creates())
	}
}

// A retry under the same key returns the same sandbox. Another request under
// it is a conflict, and keys belong to the user who sent them.
func TestIdempotencyKey(t *testing.T) {
	e := newEnv(t)
	var first, again, others daytona.Sandbox
	e.create(alice, "keyed", "Idempotency-Key", "k1").want(t, 201).into(t, &first)
	e.create(alice, "keyed", "Idempotency-Key", "k1").want(t, 201).into(t, &again)
	if first.ID != again.ID || e.fake.Creates() != 1 {
		t.Fatalf("a retry made %d sandboxes, ids %q %q", e.fake.Creates(), first.ID, again.ID)
	}
	e.create(alice, "different", "Idempotency-Key", "k1").want(t, 409)
	e.create(bob, "keyed-by-bob", "Idempotency-Key", "k1").want(t, 201).into(t, &others)
	if others.ID == first.ID {
		t.Fatal("another user got the first user's sandbox")
	}
	e.create(alice, "bad-key", "Idempotency-Key", "has a space").want(t, 400)
	e.create(alice, "bad-key", "Idempotency-Key", strings.Repeat("k", 129)).want(t, 400)

	e.fake.Remove(first.ID)
	var renewed daytona.Sandbox
	e.create(alice, "keyed", "Idempotency-Key", "k1").want(t, 201).into(t, &renewed)
	if renewed.ID == first.ID || len(e.records()) != 2 {
		t.Fatalf("after the sandbox vanished: id %q, %d records", renewed.ID, len(e.records()))
	}
}

// A sandbox that is being deleted stops counting, so its owner can create
// another at once.
func TestDeletingFreesTheLimit(t *testing.T) {
	e := newEnv(t, withLimits(func(l *daytona.Limits) { l.MaxSandboxesPerUser = 1 }))
	first := e.made(alice, "one")
	e.create(alice, "two").want(t, 409)
	e.call(alice, "DELETE", path(first.ID), nil).want(t, 204)
	e.create(alice, "two").want(t, 201)
}

// What a create may ask for is checked against the limits, and the sandbox is
// sent to Daytona at exactly that size.
func TestCreateValidationAndSize(t *testing.T) {
	e := newEnv(t, withLimits(func(l *daytona.Limits) {
		l.MaxCPU, l.MaxMemoryGiB, l.MaxDiskGiB, l.IdleMinutes = 2, 4, 10, 20
		l.Network = daytona.NetworkPolicy{BlockAll: true, AllowDomains: []string{"example.com"}, AllowCIDRs: []string{}}
	}))
	bad := func(change func(map[string]any), want int) {
		t.Helper()
		body := request("valid-name")
		change(body)
		e.call(alice, "POST", daytona.SandboxesRoute, body).want(t, want)
	}
	bad(func(b map[string]any) { b["cpu"] = 4 }, 409)
	bad(func(b map[string]any) { b["memoryGiB"] = 5 }, 409)
	bad(func(b map[string]any) { b["diskGiB"] = 11 }, 409)
	bad(func(b map[string]any) { b["idleMinutes"] = 21 }, 409)
	bad(func(b map[string]any) { b["cpu"] = 0.3 }, 400)
	bad(func(b map[string]any) { b["cpu"] = 0 }, 400)
	bad(func(b map[string]any) { b["memoryGiB"] = 0 }, 400)
	bad(func(b map[string]any) { b["idleMinutes"] = -1 }, 400)
	bad(func(b map[string]any) { b["name"] = "" }, 400)
	bad(func(b map[string]any) { b["name"] = ".hidden" }, 400)
	bad(func(b map[string]any) { b["name"] = "sbx_taken" }, 400)
	bad(func(b map[string]any) { b["name"] = "has space" }, 400)
	bad(func(b map[string]any) { b["name"] = strings.Repeat("n", 129) }, 400)
	bad(func(b map[string]any) { b["bogus"] = 1 }, 400)
	if n := e.fake.Creates(); n != 0 {
		t.Fatalf("refused requests reached Daytona: %d creates", n)
	}

	body := request("sized")
	body["cpu"], body["memoryGiB"], body["diskGiB"] = 1.5, 3, 7
	e.call(alice, "POST", daytona.SandboxesRoute, body).want(t, 201)
	created := lastCreate(t, e)
	for key, want := range map[string]float64{"cpu": 1.5, "cores_max": 1.5, "memory_mib": 3072, "memory_max_mib": 3072, "disk_mib": 7168, "disk_max_mib": 7168} {
		if created[key] != want {
			t.Fatalf("%s = %v in %v, want %v", key, created[key], created, want)
		}
	}
	if created["persistent"] != true || created["env"] != nil || created["secrets"] != nil {
		t.Fatalf("create body = %v", created)
	}
	policy, _ := created["network_policy"].(map[string]any)
	if policy["block_all"] != true {
		t.Fatalf("network_policy = %v", created["network_policy"])
	}
	labels, _ := created["labels"].(map[string]any)
	for _, key := range []string{daytona.LabelInstance, daytona.LabelOwner, daytona.LabelRequest} {
		if labels[key] == nil || labels[key] == "" {
			t.Fatalf("label %s missing in %v", key, labels)
		}
	}
	if labels[daytona.LabelOwner] == alice || strings.Contains(fmt.Sprint(labels), "example.com") {
		t.Fatalf("labels reveal the owner: %v", labels)
	}
}

// With a list of allowed images the image is required, must be on the list,
// and is created from its ID.
func TestAllowedImages(t *testing.T) {
	e := newEnv(t, withLimits(func(l *daytona.Limits) { l.AllowedImages = []string{"daytona-default"} }))
	e.create(alice, "no-image").want(t, 400)
	body := request("wrong-image")
	body["image"] = "nonexistent"
	e.call(alice, "POST", daytona.SandboxesRoute, body).want(t, 400)
	body["name"], body["image"] = "right-image", "daytona-default"
	e.call(alice, "POST", daytona.SandboxesRoute, body).want(t, 201)
	if image, _ := lastCreate(t, e)["image"].(string); !strings.HasPrefix(image, "img_") {
		t.Fatalf("created from %q, want the image ID", image)
	}
}

// Nothing can be created, started, or resumed while sandboxes are disabled,
// and everything else keeps working. Without a connection everything that
// needs Daytona answers 503, to every signed-in user.
func TestDisabledAndNotConfigured(t *testing.T) {
	e := newEnv(t)
	own := e.made(alice, "own")
	e.call(alice, "POST", path(own.ID, "stop"), nil).want(t, 200)
	e.call(admin, "PUT", daytona.LimitsRoute, daytona.DefaultLimits()).want(t, 200)

	e.create(alice, "late").want(t, 503)
	e.call(alice, "POST", path(own.ID, "start"), nil).want(t, 503)
	e.call(alice, "GET", path(own.ID), nil).want(t, 200)
	e.call(alice, "GET", daytona.SandboxesRoute, nil).want(t, 200)
	var status daytona.Status
	e.call(carol, "GET", daytona.StatusRoute, nil).want(t, 200).into(t, &status)
	if !status.Configured || status.Enabled {
		t.Fatalf("status = %+v", status)
	}
	e.call(alice, "DELETE", path(own.ID), nil).want(t, 204)

	bare := newEnv(t, notConnected)
	for _, user := range []string{alice, carol, viewer, admin} {
		bare.call(user, "GET", daytona.SandboxesRoute, nil).want(t, http.StatusServiceUnavailable)
		bare.call(user, "GET", path("sbx_1"), nil).want(t, http.StatusServiceUnavailable)
		bare.call(user, "POST", path("sbx_1", "stop"), nil).want(t, http.StatusServiceUnavailable)
	}
	bare.create(alice, "none").want(t, 503)
	bare.call(admin, "GET", daytona.ImagesRoute, nil).want(t, 503)
	bare.call(admin, "GET", daytona.UsageRoute, nil).want(t, 503)
	bare.call("", "GET", path("sbx_1"), nil).want(t, 401)
	var info daytona.Status
	bare.call(carol, "GET", daytona.StatusRoute, nil).want(t, 200).into(t, &info)
	if info.Configured || info.Reachable || len(bare.fake.Requests()) != 0 {
		t.Fatalf("status = %+v after %d requests", info, len(bare.fake.Requests()))
	}
}

// Enabling is rechecked when the room is reserved, so a create that began
// before an administrator disabled sandboxes does not go ahead.
func TestReserveRechecksEnabled(t *testing.T) {
	hook := &hookStore{}
	e := newEnv(t, withStore(hook.wrap))
	hook.beforeUpdate = func() {
		hook.beforeUpdate = nil
		limits := daytona.DefaultLimits()
		e.call(admin, "PUT", daytona.LimitsRoute, limits).want(t, 200)
	}
	e.create(alice, "too-late").want(t, 503)
	if len(e.records()) != 0 || e.fake.Creates() != 0 {
		t.Fatalf("%d records, %d creates after the refusal", len(e.records()), e.fake.Creates())
	}
}

// Sizes and counts come back through the usage report.
func TestUsage(t *testing.T) {
	e := newEnv(t)
	e.made(alice, "one")
	var usage daytona.Usage
	e.call(admin, "GET", daytona.UsageRoute, nil).want(t, 200).into(t, &usage)
	if usage.Sandboxes != 1 || usage.MaxSandboxes != daytona.DefaultMaxSandboxes {
		t.Fatalf("usage = %+v", usage)
	}
}

// A delete whose answer was lost can be retried: a sandbox that is already
// gone from Daytona counts as deleted for the one who may operate it, and
// stays unknown to everyone else.
func TestDeleteOfASandboxAlreadyGoneSucceeds(t *testing.T) {
	e := newEnv(t)
	made := e.made(alice, "vanished")
	e.fake.Remove(made.ID)

	unknown := e.call(carol, "DELETE", path("sbx_unknown"), nil).want(t, 404)
	if got := e.call(carol, "DELETE", path(made.ID), nil).want(t, 404); !bytes.Equal(got.body, unknown.body) {
		t.Fatalf("stranger's body %q differs from unknown %q", got.body, unknown.body)
	}
	e.call(alice, "DELETE", path(made.ID), nil).want(t, 204)
	if records := e.records(); len(records) != 0 {
		t.Fatalf("records = %+v, want the record dropped", records)
	}
	entries := e.audit.of(coreaudit.ActionDaytonaSandboxDelete)
	if last := entries[len(entries)-1]; !last.OK || last.Actor.Email != alice {
		t.Fatalf("last delete entry = %+v, want a success by the owner", last)
	}
	e.call(alice, "DELETE", path(made.ID), nil).want(t, 404)
}

// What Daytona is asked to create is exactly what Remote promises: a sandbox
// that persists, pauses when idle and after a day, cannot wake itself, carries
// the four labels, and holds no email address, environment, or secret.
func TestCreateBodyHoldsTheLifecycleLabelsAndNothingPrivate(t *testing.T) {
	e := newEnv(t)
	e.grantProject(carol, daytona.PermissionChatsRun, projectA)
	body := request("promised")
	body["projectId"] = projectA
	e.call(carol, "POST", daytona.SandboxesRoute, body).want(t, 201)

	var raw []byte
	for _, r := range e.fake.Requests() {
		if r.Method == http.MethodPost && r.Path == "/sandboxes" {
			raw = r.Body
		}
	}
	created := lastCreate(t, e)
	if created["persistent"] != true {
		t.Fatalf("persistent = %v, want true", created["persistent"])
	}
	policy, _ := created["lifecycle_policy"].(map[string]any)
	idle := float64(daytona.DefaultIdleMinutes * 60)
	want := map[string]any{
		"wake_on_request": false, "on_timeout": "pause", "on_idle_timeout": "pause",
		"timeout_seconds": float64(24 * 60 * 60), "idle_expiry_seconds": idle,
	}
	for key, value := range want {
		if policy[key] != value {
			t.Fatalf("lifecycle_policy[%s] = %v, want %v (policy %v)", key, policy[key], value, policy)
		}
	}
	labels, _ := created["labels"].(map[string]any)
	for _, key := range []string{daytona.LabelInstance, daytona.LabelOwner, daytona.LabelProject, daytona.LabelRequest} {
		if value, _ := labels[key].(string); value == "" {
			t.Fatalf("label %s missing from %v", key, labels)
		}
	}
	if labels[daytona.LabelProject] != projectA {
		t.Fatalf("project label = %v", labels[daytona.LabelProject])
	}
	if strings.Contains(string(raw), "@") || strings.Contains(string(raw), carol) {
		t.Fatalf("the create body holds an email address: %s", raw)
	}
	for _, key := range []string{"env", "secrets", "volumes"} {
		if value, present := created[key]; present && value != nil {
			t.Fatalf("the create body holds %s: %v", key, value)
		}
	}
}
