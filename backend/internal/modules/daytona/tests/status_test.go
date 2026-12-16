package tests

import (
	"net/http"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
	"github.com/futrx-com/remote.futrx.com/pkg/daytonatest"
)

// keyCalls counts the checks of the key Daytona received.
func keyCalls(e *env) int {
	count := 0
	for _, r := range e.fake.Requests() {
		if r.Path == "/api-keys/current" {
			count++
		}
	}
	return count
}

// status reads the status as user.
func status(t *testing.T, e *env, user string) daytona.Status {
	t.Helper()
	var got daytona.Status
	e.call(user, "GET", daytona.StatusRoute, nil).want(t, 200).into(t, &got)
	return got
}

// The status asks Daytona at most once a minute, whoever asks, and says what
// the caller may do.
func TestStatusProbeIsCached(t *testing.T) {
	e := newEnv(t)
	e.fake.ResetRequests()
	for _, user := range []string{alice, carol, viewer, admin} {
		if got := status(t, e, user); !got.Configured || !got.Enabled || !got.Reachable {
			t.Fatalf("%s: status = %+v", user, got)
		}
	}
	if n := keyCalls(e); n != 1 {
		t.Fatalf("%d probes for four callers, want 1", n)
	}
	e.clock.advance(61 * time.Second)
	status(t, e, alice)
	if n := keyCalls(e); n != 2 {
		t.Fatalf("%d probes after a minute, want 2", n)
	}
	if got := status(t, e, alice); !got.Can.Create || got.Can.ManageConnection || got.Can.ViewAll {
		t.Fatalf("alice can %+v", got.Can)
	}
	if got := status(t, e, admin); !got.Can.ManageConnection || !got.Can.ViewAll || !got.Can.ManageAll {
		t.Fatalf("admin can %+v", got.Can)
	}
}

// A failing Daytona is shown with a fixed sentence that carries nothing from
// the answer.
func TestStatusReasonIsAFixedSentence(t *testing.T) {
	e := newEnv(t)
	e.fake.SetKey("rotated")
	got := status(t, e, alice)
	if got.Reachable || got.Reason != "Daytona refused the stored API key." {
		t.Fatalf("status = %+v", got)
	}
}

// The probe reads the connection after the cache's generation, so a
// connection changed while a status is being made is not answered for with
// the old connection's result.
func TestStatusProbeUsesTheConnectionOfNow(t *testing.T) {
	hook := &hookStore{}
	e := newEnv(t, withStore(hook.wrap))
	second := daytonatest.New(daytonatest.Options{Key: "second_key_for_tests_only", ProjectID: "11111111-2222-3333-4444-555555555555"})
	server := newServer(t, second)
	evidence.secret("second_key_for_tests_only")
	e.fake.SetKey("rotated")
	hook.afterConnection = func() {
		body := map[string]string{"apiUrl": server.URL, "apiKey": "second_key_for_tests_only"}
		e.call(admin, http.MethodPut, daytona.ConnectionRoute, body).want(t, 200)
	}
	for round := 0; round < 2; round++ {
		if got := status(t, e, alice); !got.Reachable {
			t.Fatalf("round %d: status = %+v, want the new connection's answer", round, got)
		}
	}
}
