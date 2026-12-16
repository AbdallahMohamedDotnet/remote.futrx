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

func TestConfigNeedsNoKeyAndNamesTheGateway(t *testing.T) {
	_, srv, contract := newFake(t, daytonatest.Options{SSHHost: "gateway.example.test", SSHPort: 2222})
	status, raw := call(t, contract, srv, "", "GET", "/config", "", "", nil)
	gateway, _ := decode(t, raw)["ssh_gateway"].(map[string]any)
	if status != 200 || gateway["host"] != "gateway.example.test" || gateway["port"] != float64(2222) {
		t.Fatalf("config = %d %s", status, raw)
	}
	_, srv, _ = newFake(t, daytonatest.Options{})
	req, _ := http.NewRequest("GET", srv.URL+"/config", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if _, present := decode(t, body)["ssh_gateway"]; resp.StatusCode != 200 || present {
		t.Errorf("a server without a gateway answered %d %s", resp.StatusCode, body)
	}
}

func TestSecretsMatchContract(t *testing.T) {
	fake, srv, contract := newFake(t, daytonatest.Options{})
	key := daytonatest.DefaultKey
	body := `{"value":"s3cret-value","allowed_domains":["API.Example.com","api.example.com.","*.Example.org","api.example.com"],"description":"first"}`

	status, raw := call(t, contract, srv, key, "PUT", "/secrets/MY_KEY", "", body, nil)
	meta := decode(t, raw)
	if status != 201 || meta["name"] != "MY_KEY" || meta["description"] != "first" || strings.Contains(string(raw), "s3cret-value") {
		t.Fatalf("create = %d %s", status, raw)
	}
	if domains := meta["allowed_domains"].([]any); len(domains) != 2 || domains[0] != "api.example.com" || domains[1] != "*.example.org" {
		t.Errorf("allowed_domains = %v, want lower case, deduplicated in order", domains)
	}
	value, domains, found := fake.Secret("MY_KEY")
	if !found || value != "s3cret-value" || len(domains) != 2 {
		t.Errorf("stored = %q %v %v", value, domains, found)
	}

	// A replacement keeps the description when none is sent, and answers 200.
	status, raw = call(t, contract, srv, key, "PUT", "/secrets/MY_KEY", "", `{"value":"other-value","allowed_domains":["api.example.net"]}`, nil)
	if status != 200 || decode(t, raw)["description"] != "first" {
		t.Errorf("replace = %d %s", status, raw)
	}
	if value, _, _ := fake.Secret("MY_KEY"); value != "other-value" {
		t.Errorf("the value was not replaced: %q", value)
	}
	if status, raw = call(t, contract, srv, key, "PUT", "/secrets/MY_KEY", "", body, map[string]string{"If-None-Match": "*"}); status != 412 || decode(t, raw)["code"] != "SECRET_ALREADY_EXISTS" {
		t.Errorf("create-only over an existing secret = %d %s", status, raw)
	}

	status, raw = call(t, contract, srv, key, "GET", "/secrets/MY_KEY", "", "", nil)
	if status != 200 || strings.Contains(string(raw), "other-value") {
		t.Errorf("get = %d %s", status, raw)
	}
	if status, _ = call(t, contract, srv, key, "GET", "/secrets/NOPE", "", "", nil); status != 404 {
		t.Errorf("get of a missing secret = %d, want 404", status)
	}
	if status, _ = call(t, contract, srv, key, "DELETE", "/secrets/MY_KEY", "", "", nil); status != 204 {
		t.Errorf("delete = %d, want 204", status)
	}
	if status, _ = call(t, contract, srv, key, "DELETE", "/secrets/MY_KEY", "", "", nil); status != 404 {
		t.Errorf("delete of a missing secret = %d, want 404", status)
	}
	if _, _, found := fake.Secret("MY_KEY"); found || len(fake.SecretNames()) != 0 {
		t.Error("the secret survived its deletion")
	}
}

func TestSecretValidation(t *testing.T) {
	_, srv, contract := newFake(t, daytonatest.Options{})
	key := daytonatest.DefaultKey
	valid := `["api.example.com"]`
	cases := map[string]struct{ name, body string }{
		"name with a dot":        {"a.b", `{"value":"v","allowed_domains":` + valid + `}`},
		"name with a digit lead": {"1abc", `{"value":"v","allowed_domains":` + valid + `}`},
		"name too long":          {strings.Repeat("a", 257), `{"value":"v","allowed_domains":` + valid + `}`},
		"no value":               {"ok", `{"allowed_domains":` + valid + `}`},
		"empty value":            {"ok", `{"value":"","allowed_domains":` + valid + `}`},
		"value too large":        {"ok", `{"value":"` + strings.Repeat("v", 64<<10+1) + `","allowed_domains":` + valid + `}`},
		"no domains":             {"ok", `{"value":"v"}`},
		"empty domains":          {"ok", `{"value":"v","allowed_domains":[]}`},
		"too many domains":       {"ok", `{"value":"v","allowed_domains":[` + manyDomains(51) + `]}`},
		"a scheme":               {"ok", `{"value":"v","allowed_domains":["https://api.example.com"]}`},
		"a path":                 {"ok", `{"value":"v","allowed_domains":["api.example.com/v1"]}`},
		"a port":                 {"ok", `{"value":"v","allowed_domains":["api.example.com:443"]}`},
		"a space":                {"ok", `{"value":"v","allowed_domains":["api example.com"]}`},
		"a leading dot":          {"ok", `{"value":"v","allowed_domains":[".example.com"]}`},
		"an empty label":         {"ok", `{"value":"v","allowed_domains":["a..example.com"]}`},
		"one label":              {"ok", `{"value":"v","allowed_domains":["localhost"]}`},
		"an IP address":          {"ok", `{"value":"v","allowed_domains":["10.0.0.1"]}`},
		"a public suffix":        {"ok", `{"value":"v","allowed_domains":["*.com"]}`},
		"a two-part suffix":      {"ok", `{"value":"v","allowed_domains":["*.co.uk"]}`},
		"any with others":        {"ok", `{"value":"v","allowed_domains":["*","api.example.com"]}`},
		"unknown field":          {"ok", `{"value":"v","allowed_domains":` + valid + `,"extra":1}`},
		"description too long":   {"ok", `{"value":"v","allowed_domains":` + valid + `,"description":"` + strings.Repeat("d", 1025) + `"}`},
	}
	for name, c := range cases {
		status, raw := call(t, contract, srv, key, "PUT", "/secrets/"+c.name, "", c.body, nil)
		if status != 400 {
			t.Errorf("%s: status = %d, want 400 (%s)", name, status, raw)
		}
	}
	for _, domains := range []string{`["*"]`, `["*.example.com"]`, `["a-b.example.com","x.y.example.org"]`} {
		if status, raw := call(t, contract, srv, key, "PUT", "/secrets/OK", "", `{"value":"v","allowed_domains":`+domains+`}`, nil); status != 201 && status != 200 {
			t.Errorf("%s: status = %d (%s)", domains, status, raw)
		}
	}
}

func TestSecretPermissions(t *testing.T) {
	fake, srv, contract := newFake(t, daytonatest.Options{Permissions: []string{daytonatest.ReadSandboxes}})
	key := daytonatest.DefaultKey
	body := `{"value":"v","allowed_domains":["api.example.com"]}`
	if status, _ := call(t, contract, srv, "", "PUT", "/secrets/A", "", body, nil); status != 401 {
		t.Errorf("no key = %d, want 401", status)
	}
	for _, c := range []struct{ method, permission string }{
		{"PUT", daytonatest.WriteSecrets}, {"GET", daytonatest.ReadSecrets}, {"DELETE", daytonatest.DeleteSecrets},
	} {
		sent := ""
		if c.method == "PUT" {
			sent = body
		}
		if status, _ := call(t, contract, srv, key, c.method, "/secrets/A", "", sent, nil); status != 403 {
			t.Errorf("%s without %s = %d, want 403", c.method, c.permission, status)
		}
		fake.SetPermissions(c.permission)
		status, _ := call(t, contract, srv, key, c.method, "/secrets/A", "", sent, nil)
		if status == 403 {
			t.Errorf("%s with %s = %d", c.method, c.permission, status)
		}
	}
	fake.SetPermissions()
}

func TestDefaultKeyHoldsTheSecretPermissions(t *testing.T) {
	_, srv, contract := newFake(t, daytonatest.Options{})
	_, raw := call(t, contract, srv, daytonatest.DefaultKey, "GET", "/api-keys/current", "", "", nil)
	granted := decode(t, raw)["project_permissions"].([]any)
	for _, want := range []string{daytonatest.ReadSecrets, daytonatest.WriteSecrets, daytonatest.DeleteSecrets} {
		found := false
		for _, name := range granted {
			found = found || name == want
		}
		if !found {
			t.Errorf("the default key lacks %s: %v", want, granted)
		}
	}
}

// manyDomains returns count distinct quoted host names, separated by commas.
func manyDomains(count int) string {
	names := make([]string, count)
	for i := range names {
		names[i] = `"h` + strings.Repeat("a", i) + `.example.com"`
	}
	return strings.Join(names, ",")
}

func TestSandboxSecretsMatchContract(t *testing.T) {
	fake, srv, contract := newFake(t, daytonatest.Options{})
	key := daytonatest.DefaultKey
	for _, name := range []string{"ONE", "TWO"} {
		call(t, contract, srv, key, "PUT", "/secrets/"+name, "", `{"value":"v","allowed_domains":["api.example.com"]}`, nil)
	}
	status, raw := call(t, contract, srv, key, "POST", "/sandboxes", "", `{"name":"withsecrets","secrets":["ONE",{"name":"TWO","env":"TWO_ENV"}]}`, nil)
	if status != 202 {
		t.Fatalf("create with secrets = %d %s", status, raw)
	}
	id := decode(t, raw)["id"].(string)
	if got := fake.Attachments(id); len(got) != 2 || got["ONE"] != "ONE" || got["TWO"] != "TWO_ENV" {
		t.Fatalf("attachments = %v", got)
	}
	if status, _ = call(t, contract, srv, key, "POST", "/sandboxes", "", `{"name":"unknown","secrets":["NOPE"]}`, nil); status != 400 {
		t.Errorf("an unknown secret = %d, want 400", status)
	}

	req, _ := http.NewRequest("GET", srv.URL+"/sandboxes/"+id+"/secrets", nil)
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	etag := resp.Header.Get("ETag")
	if resp.StatusCode != 200 || etag == "" {
		t.Fatalf("get = %d etag %q %s", resp.StatusCode, etag, raw)
	}
	if err := contract.ValidateResponse("GET", "/sandboxes/"+id+"/secrets", 200, raw); err != nil {
		t.Error(err)
	}
	put := func(match, body string) (int, []byte) {
		header := map[string]string{}
		if match != "" {
			header["If-Match"] = match
		}
		return call(t, contract, srv, key, "PUT", "/sandboxes/"+id+"/secrets", "", body, header)
	}
	if status, _ = put("", `{"secrets":["ONE"]}`); status != 428 {
		t.Errorf("without If-Match = %d, want 428", status)
	}
	if status, _ = put(`"stale"`, `{"secrets":["ONE"]}`); status != 412 {
		t.Errorf("stale = %d, want 412", status)
	}
	if status, _ = put(etag, `{"secrets":[{"name":"TWO","env":"OTHER"}]}`); status != 400 {
		t.Errorf("moving an attached secret to another variable = %d, want 400", status)
	}
	if status, raw = put(etag, `{"secrets":[{"name":"TWO"}]}`); status != 202 || fake.Attachments(id)["TWO"] != "TWO_ENV" || len(fake.Attachments(id)) != 1 {
		t.Errorf("replace = %d %s, attachments %v", status, raw, fake.Attachments(id))
	}
	if status, _ = put(etag, `{"secrets":[]}`); status != 412 {
		t.Errorf("an old token after a change = %d, want 412", status)
	}

	if status, _ = call(t, contract, srv, key, "DELETE", "/secrets/TWO", "", "", nil); status != 409 {
		t.Errorf("deleting a secret in use = %d, want 409", status)
	}
	if status, _ = call(t, contract, srv, key, "DELETE", "/secrets/ONE", "", "", nil); status != 204 {
		t.Errorf("deleting a secret not in use = %d, want 204", status)
	}
}
