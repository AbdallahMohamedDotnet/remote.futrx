package tests

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona/integration/daytonaapi"
	"github.com/futrx-com/remote.futrx.com/pkg/daytonatest"
)

// adapterConn is a connection to a server the test runs.
func adapterConn(server *httptest.Server, key string) daytona.Connection {
	return daytona.Connection{APIURL: server.URL, APIKey: daytona.Secret(key), ProjectID: "p"}
}

// Daytona's refusals become the module's own errors, by what Daytona said,
// and no error holds the key, the address, or Daytona's words.
func TestAdapterMapsRefusals(t *testing.T) {
	fake := daytonatest.New(daytonatest.Options{})
	server := newServer(t, fake)
	client := daytonaapi.New()
	conn := adapterConn(server, daytonatest.DefaultKey)
	cases := []struct {
		status int
		want   error
	}{
		{401, daytona.ErrDaytonaCredentials}, {403, daytona.ErrDaytonaCredentials},
		{404, daytona.ErrNotFound}, {409, daytona.ErrRemoteConflict},
		{402, daytona.ErrRemoteBudget}, {429, daytona.ErrRemoteRateLimit},
		{400, daytona.ErrRemoteRejected}, {422, daytona.ErrRemoteRejected},
		{500, daytona.ErrRemoteUncertain}, {502, daytona.ErrRemoteUncertain},
		{503, daytona.ErrRemoteUnavailable},
	}
	for _, c := range cases {
		fake.Inject(daytonatest.Fault{Method: http.MethodGet, Path: "/sandboxes/sbx_x", Count: 1000, Status: c.status})
		_, err := client.Get(context.Background(), conn, "sbx_x")
		fake.ClearFaults()
		if !errors.Is(err, c.want) {
			t.Fatalf("status %d: error = %v, want %v", c.status, err, c.want)
		}
		text := err.Error()
		if strings.Contains(text, daytonatest.DefaultKey) || strings.Contains(text, server.URL) || strings.Contains(text, "injected fault") {
			t.Fatalf("status %d: the error holds more than the module's words: %q", c.status, text)
		}
		for chain := err; chain != nil; chain = errors.Unwrap(chain) {
			switch chain.(type) {
			case *daytona.RemoteError:
			default:
				if !errors.Is(c.want, chain) {
					t.Fatalf("status %d: the chain reaches %T", c.status, chain)
				}
			}
		}
	}
}

// A 404 that is not Daytona's own answer, such as a proxy's page, does not
// say the sandbox is gone.
func TestAdapterDoesNotTakeAProxyNotFoundForAMissingSandbox(t *testing.T) {
	server := newServer(t, http.NotFoundHandler())
	_, err := daytonaapi.New().Get(context.Background(), adapterConn(server, daytonatest.DefaultKey), "sbx_x")
	if err == nil || errors.Is(err, daytona.ErrNotFound) || !errors.Is(err, daytona.ErrRemoteUnavailable) {
		t.Fatalf("error = %v, want Daytona unavailable and not a missing sandbox", err)
	}
}

// The owner's record survives a proxy answering 404 for their sandbox.
func TestProxyNotFoundDoesNotDropTheRecord(t *testing.T) {
	e := newEnv(t)
	made := e.made(alice, "kept")
	e.plain404.Store(true)
	e.call(alice, "GET", path(made.ID), nil).want(t, 502)
	e.call(alice, "POST", path(made.ID, "stop"), nil).want(t, 502)
	e.call(alice, "GET", daytona.SandboxesRoute, nil).want(t, 200)
	reconcile(t, e)
	if records := e.records(); len(records) != 1 || records[0].DaytonaID != made.ID {
		t.Fatalf("records = %+v, want the sandbox kept", records)
	}
	e.plain404.Store(false)
	e.call(alice, "GET", path(made.ID), nil).want(t, 200)
}

// An unreachable or silent Daytona is reported as an answer that may or may
// not have taken effect, and a redirect as a refusal.
func TestAdapterTransportFailures(t *testing.T) {
	closed := httptest.NewServer(http.NotFoundHandler())
	conn := adapterConn(closed, daytonatest.DefaultKey)
	closed.Close()
	_, err := daytonaapi.New().CurrentKey(context.Background(), conn)
	if !errors.Is(err, daytona.ErrRemoteUncertain) || strings.Contains(err.Error(), closed.URL) {
		t.Fatalf("error = %v", err)
	}

	redirector := newServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://127.0.0.1:1/x", http.StatusFound)
	}))
	_, err = daytonaapi.New().CurrentKey(context.Background(), adapterConn(redirector, daytonatest.DefaultKey))
	if !errors.Is(err, daytona.ErrRemoteUnavailable) {
		t.Fatalf("error = %v, want unavailable for a redirect", err)
	}
}

// What a key may do is read from Daytona, and the key is sent only as the
// bearer token.
func TestAdapterReadsTheKey(t *testing.T) {
	fake := daytonatest.New(daytonatest.Options{Permissions: []string{daytonatest.ReadSandboxes}})
	server := newServer(t, fake)
	info, err := daytonaapi.New().CurrentKey(context.Background(), adapterConn(server, daytonatest.DefaultKey))
	if err != nil || info.ProjectID == "" || len(info.Permissions) != 1 || info.Permissions[0] != "read:sandboxes" {
		t.Fatalf("info = %+v, %v", info, err)
	}
	for _, r := range fake.Requests() {
		if r.Authorization != "Bearer "+daytonatest.DefaultKey || strings.Contains(r.Path+r.Query, daytonatest.DefaultKey) {
			t.Fatalf("request %s %s?%s carries the key as %q", r.Method, r.Path, r.Query, r.Authorization)
		}
	}
}
