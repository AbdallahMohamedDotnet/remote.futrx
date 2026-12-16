package daytonatest_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/pkg/daytonatest"
)

// call sends a request to the fake and checks both sides of it against the
// contract. It returns the status and the body.
func call(t *testing.T, contract *daytonatest.Contract, srv *httptest.Server, key, method, path, query, body string, header map[string]string) (int, []byte) {
	t.Helper()
	target := srv.URL + path
	if query != "" {
		target += "?" + query
	}
	req, err := http.NewRequest(method, target, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	req.Header.Set("Content-Type", "application/json")
	for name, value := range header {
		req.Header.Set(name, value)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.Header.Get(daytonatest.TraceHeader) == "" {
		t.Errorf("%s %s: no %s header", method, path, daytonatest.TraceHeader)
	}
	if err := contract.ValidateRequest(method, path, query, []byte(body)); err != nil && resp.StatusCode < 400 {
		t.Errorf("request: %v", err)
	}
	if err := contract.ValidateResponse(method, path, resp.StatusCode, raw); err != nil && !(resp.StatusCode == 404 && strings.Contains(err.Error(), "not in the contract")) {
		t.Errorf("response: %v\n%s", err, raw)
	}
	return resp.StatusCode, raw
}

// decode reads a JSON object.
func decode(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, raw)
	}
	return out
}

func newFake(t *testing.T, opts daytonatest.Options) (*daytonatest.Server, *httptest.Server, *daytonatest.Contract) {
	t.Helper()
	contract, err := daytonatest.LoadContract()
	if err != nil {
		t.Fatal(err)
	}
	fake := daytonatest.New(opts)
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	return fake, srv, contract
}

func TestLifecycleMatchesContract(t *testing.T) {
	fake, srv, contract := newFake(t, daytonatest.Options{Latency: time.Second})
	key := daytonatest.DefaultKey

	status, raw := call(t, contract, srv, key, "GET", "/api-keys/current", "", "", nil)
	if status != 200 || decode(t, raw)["project_id"] == "" {
		t.Fatalf("current key: %d %s", status, raw)
	}

	create := `{"name":"box","cpu":1,"memory_mib":1024,"disk_mib":3072,"labels":{"a":"b"},"persistent":true}`
	status, raw = call(t, contract, srv, key, "POST", "/sandboxes", "", create, nil)
	if status != 202 {
		t.Fatalf("create: %d %s", status, raw)
	}
	id := decode(t, raw)["id"].(string)
	if decode(t, raw)["status"] != "pending" {
		t.Errorf("a new sandbox starts pending: %s", raw)
	}

	// Start is refused while the sandbox is still coming up.
	if status, _ = call(t, contract, srv, key, "POST", "/sandboxes/"+id+"/stop", "", "", nil); status != 409 {
		t.Errorf("stop while pending = %d, want 409", status)
	}
	fake.Advance(10 * time.Second)
	_, raw = call(t, contract, srv, key, "GET", "/sandboxes/"+id, "", "", nil)
	if decode(t, raw)["status"] != "running" {
		t.Errorf("after the latency the sandbox runs: %s", raw)
	}
	for _, step := range []struct{ action, want string }{
		{"stop", "stopped"}, {"start", "running"}, {"pause", "paused"}, {"resume", "running"},
	} {
		if status, raw = call(t, contract, srv, key, "POST", "/sandboxes/"+id+"/"+step.action, "", "", nil); status != 202 {
			t.Fatalf("%s: %d %s", step.action, status, raw)
		}
		fake.Advance(10 * time.Second)
		_, raw = call(t, contract, srv, key, "GET", "/sandboxes/"+id, "", "", nil)
		if got := decode(t, raw)["status"]; got != step.want {
			t.Errorf("after %s status = %v, want %s", step.action, got, step.want)
		}
	}
	if status, _ = call(t, contract, srv, key, "POST", "/sandboxes/"+id+"/resume", "", "", nil); status != 409 {
		t.Errorf("resume of a running sandbox = %d, want 409", status)
	}

	labels := url.QueryEscape(`{"a":"b"}`)
	_, raw = call(t, contract, srv, key, "GET", "/sandboxes/search", "labels="+labels+"&limit=10", "", nil)
	if n := len(decode(t, raw)["sandboxes"].([]any)); n != 1 {
		t.Errorf("search found %d sandboxes, want 1", n)
	}
	_, raw = call(t, contract, srv, key, "GET", "/sandboxes", "", "", nil)
	if n := len(decode(t, raw)["sandboxes"].([]any)); n != 1 {
		t.Errorf("list found %d sandboxes, want 1", n)
	}

	if status, _ = call(t, contract, srv, key, "DELETE", "/sandboxes/"+id, "", "", nil); status != 202 {
		t.Fatalf("delete = %d", status)
	}
	fake.Advance(10 * time.Second)
	if status, _ = call(t, contract, srv, key, "GET", "/sandboxes/"+id, "", "", nil); status != 404 {
		t.Errorf("a deleted sandbox answers %d, want 404", status)
	}
}

func TestCreateValidationAndIdempotency(t *testing.T) {
	fake, srv, contract := newFake(t, daytonatest.Options{})
	key := daytonatest.DefaultKey
	body := `{"name":"one","cpu":1,"memory_mib":1024,"disk_mib":3072}`

	if status, _ := call(t, contract, srv, key, "POST", "/sandboxes", "", `{"name":"x","bogus":1}`, nil); status != 400 {
		t.Errorf("an unknown field = %d, want 400", status)
	}
	if status, _ := call(t, contract, srv, key, "POST", "/sandboxes", "", `{"name":"sbx_bad"}`, nil); status != 400 {
		t.Errorf("a reserved name = %d, want 400", status)
	}
	header := map[string]string{"Idempotency-Key": "k1"}
	_, first := call(t, contract, srv, key, "POST", "/sandboxes", "", body, header)
	_, again := call(t, contract, srv, key, "POST", "/sandboxes", "", body, header)
	if decode(t, first)["id"] != decode(t, again)["id"] || fake.Creates() != 1 {
		t.Errorf("the same key and body must give one sandbox: %s / %s, creates=%d", first, again, fake.Creates())
	}
	other := `{"name":"two","cpu":1,"memory_mib":1024,"disk_mib":3072}`
	if status, raw := call(t, contract, srv, key, "POST", "/sandboxes", "", other, header); status != 409 || decode(t, raw)["code"] != "IDEMPOTENCY_KEY_REUSED" {
		t.Errorf("the same key with another body = %d %s", status, raw)
	}
	if status, _ := call(t, contract, srv, key, "POST", "/sandboxes", "", body, nil); status != 409 {
		t.Errorf("a duplicate name = %d, want 409", status)
	}
}

func TestAuthAndPermissions(t *testing.T) {
	fake, srv, contract := newFake(t, daytonatest.Options{Permissions: []string{daytonatest.ReadSandboxes}})
	if status, _ := call(t, contract, srv, "", "GET", "/sandboxes", "", "", nil); status != 401 {
		t.Errorf("no key = %d, want 401", status)
	}
	if status, _ := call(t, contract, srv, "wrong", "GET", "/sandboxes", "", "", nil); status != 401 {
		t.Errorf("wrong key = %d, want 401", status)
	}
	if status, _ := call(t, contract, srv, daytonatest.DefaultKey, "POST", "/sandboxes", "", `{"name":"a"}`, nil); status != 403 {
		t.Errorf("create without write = %d, want 403", status)
	}
	if status, _ := call(t, contract, srv, daytonatest.DefaultKey, "GET", "/images", "", "", nil); status != 403 {
		t.Errorf("images without read:images = %d, want 403", status)
	}
	if status, _ := call(t, contract, srv, daytonatest.DefaultKey, "GET", "/nothing", "", "", nil); status != 404 {
		t.Errorf("an unknown route = %d, want 404", status)
	}
	fake.SetPermissions(daytonatest.ReadImages, daytonatest.ReadSpending)
	if status, raw := call(t, contract, srv, daytonatest.DefaultKey, "GET", "/images", "", "", nil); status != 200 || !bytes.Contains(raw, []byte("img_")) {
		t.Errorf("images = %d %s", status, raw)
	}
	if status, _ := call(t, contract, srv, daytonatest.DefaultKey, "GET", "/usage/budget", "", "", nil); status != 200 {
		t.Errorf("budget = %d", status)
	}
}

func TestFaults(t *testing.T) {
	fake, srv, contract := newFake(t, daytonatest.Options{})
	key := daytonatest.DefaultKey
	body := `{"name":"fa","cpu":1,"memory_mib":1024,"disk_mib":3072}`

	fake.Inject(daytonatest.Fault{Method: "POST", Path: "/sandboxes", Status: 429, RetryAfter: 3})
	if status, _ := call(t, contract, srv, key, "POST", "/sandboxes", "", body, nil); status != 429 {
		t.Errorf("injected 429 = %d", status)
	}
	if fake.Creates() != 0 {
		t.Error("a refused create must not create")
	}

	fake.Inject(daytonatest.Fault{Method: "POST", Path: "/sandboxes", Mode: daytonatest.Drop})
	req, _ := http.NewRequest("POST", srv.URL+"/sandboxes", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+key)
	if resp, err := http.DefaultClient.Do(req); err == nil {
		resp.Body.Close()
		t.Error("a dropped connection must fail the request")
	}
	if fake.Creates() != 1 {
		t.Errorf("a dropped answer still creates: creates=%d", fake.Creates())
	}

	fake.SetStaleSearch(true)
	id := fake.Seed("foreign", map[string]string{"x": "y"})
	if len(fake.Sandboxes()) != 2 {
		t.Errorf("sandboxes = %v", fake.Sandboxes())
	}
	fake.Remove(id)
	if len(fake.Sandboxes()) != 1 {
		t.Errorf("after Remove sandboxes = %v", fake.Sandboxes())
	}
	if len(fake.Requests()) == 0 {
		t.Error("requests are recorded")
	}
}
