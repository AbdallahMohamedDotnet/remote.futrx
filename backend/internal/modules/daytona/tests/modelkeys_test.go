package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
	"github.com/futrx-com/remote.futrx.com/pkg/daytonatest"
)

// The model keys the suite uses. Neither may appear in anything Remote keeps
// or says.
const (
	keyOne = "sk-ant-api03-MODELKEYONE-1234"
	keyTwo = "sk-ant-api03-MODELKEYTWO-5678"
)

// modelKeyRoute is the route of one provider's key.
func modelKeyRoute(provider string) string { return daytona.ModelKeysRoute + "/" + provider }

// putKey sets a provider's key as user and returns the answer.
func (e *env) putKey(user, provider, key string) reply {
	e.t.Helper()
	if trimmed := strings.TrimSpace(key); len(trimmed) >= daytona.MinKeyLength {
		evidence.secret(trimmed)
	}
	return e.call(user, http.MethodPut, modelKeyRoute(provider), map[string]string{"apiKey": key})
}

// secretName is the name of the Daytona secret for a provider.
func (e *env) secretName(provider string) string {
	return daytona.SecretName(e.state().InstanceID, provider)
}

// viaDaytona sends a request straight to Daytona, as the Daytona key's owner.
func (e *env) viaDaytona(method, path string) int {
	e.t.Helper()
	request, err := http.NewRequest(method, e.daytona.URL+path, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+daytonatest.DefaultKey)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		e.t.Fatal(err)
	}
	_ = response.Body.Close()
	return response.StatusCode
}

// A key goes to Daytona as a secret limited to its provider's host, and
// Remote keeps its name, hint, and time but never the key.
func TestModelKeyGoesToDaytonaAndIsNeverKept(t *testing.T) {
	e := newEnv(t)
	var info daytona.ModelKeyInfo
	e.putKey(admin, "anthropic", keyOne).want(t, 200).into(t, &info)
	if !info.KeySet || info.Provider != "anthropic" || info.KeyHint != "1234" || info.UpdatedAt != e.clock.now().UnixMilli() {
		t.Fatalf("info = %+v", info)
	}
	name := e.secretName("anthropic")
	value, domains, found := e.fake.Secret(name)
	if !found || value != keyOne || len(domains) != 1 || domains[0] != "api.anthropic.com" {
		t.Fatalf("Daytona holds %q for %v (found %v)", value, domains, found)
	}
	var sent map[string]any
	for _, r := range e.fake.Requests() {
		if r.Method == http.MethodPut && r.Path == "/secrets/"+name {
			_ = json.Unmarshal(r.Body, &sent)
		}
	}
	if sent["description"] != daytona.SecretDescription(e.state().InstanceID) {
		t.Fatalf("the secret was written with description %v, want the fixed text", sent["description"])
	}

	state := e.state()
	if len(state.ModelKeys) != 1 || state.ModelKeys[0] != (daytona.ModelKey{
		Provider: "anthropic", SecretName: name, DaytonaProjectID: connection(t, e).ProjectID, KeyHint: "1234", UpdatedAt: info.UpdatedAt,
	}) {
		t.Fatalf("model keys = %+v", state.ModelKeys)
	}
	files, _ := filepath.Glob(filepath.Join(e.dir, daytona.DataDirectory, "*"))
	for _, file := range files {
		raw, _ := os.ReadFile(file)
		if strings.Contains(string(raw), keyOne) {
			t.Fatalf("%s holds the model key", file)
		}
	}
	for _, entry := range e.audit.of(coreaudit.ActionDaytonaModelKeyUpdate) {
		raw, _ := json.Marshal(entry)
		if strings.Contains(string(raw), keyOne) || strings.Contains(string(raw), "1234") || entry.Target.Name != "anthropic" || !entry.OK {
			t.Fatalf("audit entry = %s", raw)
		}
	}
	if n := len(e.audit.of(coreaudit.ActionDaytonaModelKeyUpdate)); n != 1 {
		t.Fatalf("%d update entries, want 1", n)
	}

	connection := connection(t, e)
	if len(connection.ModelKeys) != 2 || connection.ModelKeys[0].Provider != "anthropic" || !connection.ModelKeys[0].KeySet ||
		connection.ModelKeys[1].Provider != "openai" || connection.ModelKeys[1].KeySet {
		t.Fatalf("model keys of the connection = %+v", connection.ModelKeys)
	}
}

// A key of either provider is limited to that provider's host, a replaced key
// replaces the old value, and a short key shows no hint.
func TestModelKeyReplacementAndProviders(t *testing.T) {
	e := newEnv(t)
	e.putKey(admin, "openai", "  "+keyOne+"  ").want(t, 200)
	if value, domains, _ := e.fake.Secret(e.secretName("openai")); value != keyOne || domains[0] != "api.openai.com" {
		t.Fatalf("Daytona holds %q for %v, want the trimmed key for the OpenAI host", value, domains)
	}
	e.putKey(admin, "openai", keyTwo).want(t, 200)
	if value, _, _ := e.fake.Secret(e.secretName("openai")); value != keyTwo {
		t.Fatalf("Daytona still holds %q", value)
	}
	if keys := e.state().ModelKeys; len(keys) != 1 || keys[0].KeyHint != "5678" {
		t.Fatalf("model keys = %+v, want the one replaced", keys)
	}
	var info daytona.ModelKeyInfo
	e.putKey(admin, "anthropic", "short-key").want(t, 200).into(t, &info)
	if !info.KeySet || info.KeyHint != "" {
		t.Fatalf("info = %+v, want no hint for a short key", info)
	}
	for _, bad := range []string{"", "short", "has a space inside", strings.Repeat("k", daytona.MaxKeyLength+1), "tab\tinside-key"} {
		e.putKey(admin, "anthropic", bad).want(t, 400)
	}
	e.call(admin, http.MethodPut, modelKeyRoute("anthropic"), []byte(`{"apiKey":"`+keyOne+`","extra":1}`)).want(t, 400)
	e.call(admin, http.MethodPut, modelKeyRoute("anthropic"), []byte(`{}`)).want(t, 400)
	e.putKey(admin, "gemini", keyOne).want(t, 404)
	e.call(admin, http.MethodDelete, modelKeyRoute("gemini"), nil).want(t, 404)
}

// Removing a key deletes the Daytona secret and forgets the record, also
// when Remote has no record, and a secret already gone counts as deleted.
func TestModelKeyRemoval(t *testing.T) {
	e := newEnv(t)
	e.putKey(admin, "anthropic", keyOne).want(t, 200)
	name := e.secretName("anthropic")
	e.call(admin, http.MethodDelete, modelKeyRoute("anthropic"), nil).want(t, 204)
	if _, _, found := e.fake.Secret(name); found || len(e.state().ModelKeys) != 0 {
		t.Fatalf("the key survived: found %v, records %+v", found, e.state().ModelKeys)
	}
	if keys := connection(t, e).ModelKeys; keys[0].KeySet {
		t.Fatalf("the connection still reports a key: %+v", keys)
	}

	// An answer was lost: Daytona holds the secret and Remote has no record.
	e.fake.Inject(daytonatest.Fault{Method: http.MethodPut, Path: "/secrets/*", Mode: daytonatest.Drop, Count: 1000})
	e.putKey(admin, "anthropic", keyTwo).want(t, 502)
	e.fake.ClearFaults()
	if keys := e.state().ModelKeys; !secretFound(e, name) || len(keys) != 1 || !keys[0].Unconfirmed {
		t.Fatalf("setup: found %v, records %+v", secretFound(e, name), keys)
	}
	e.call(admin, http.MethodDelete, modelKeyRoute("anthropic"), nil).want(t, 204)
	if _, _, found := e.fake.Secret(name); found {
		t.Fatal("Daytona still holds a secret Remote had no record of")
	}

	// The secret is already gone from Daytona.
	e.putKey(admin, "anthropic", keyOne).want(t, 200)
	if status := e.viaDaytona(http.MethodDelete, "/secrets/"+name); status != 204 {
		t.Fatalf("direct delete = %d", status)
	}
	e.call(admin, http.MethodDelete, modelKeyRoute("anthropic"), nil).want(t, 204)
	if len(e.state().ModelKeys) != 0 {
		t.Fatalf("the record survived: %+v", e.state().ModelKeys)
	}
	if n := len(e.audit.of(coreaudit.ActionDaytonaModelKeyDelete)); n != 3 {
		t.Fatalf("%d delete entries, want 3", n)
	}
}

// When Daytona fails, a set keeps the old record, and a delete keeps the
// record and the secret so that it can be retried.
func TestModelKeyFailuresKeepTheRecord(t *testing.T) {
	e := newEnv(t)
	e.putKey(admin, "anthropic", keyOne).want(t, 200)
	before := e.state().ModelKeys

	for name, fault := range map[string]daytonatest.Fault{
		"refused": {Method: http.MethodPut, Path: "/secrets/*", Status: 503},
		"lost":    {Method: http.MethodPut, Path: "/secrets/*", Mode: daytonatest.Drop},
	} {
		fault.Count = 1000
		e.fake.Inject(fault)
		got := e.putKey(admin, "anthropic", keyTwo)
		e.fake.ClearFaults()
		if got.status != 502 {
			t.Fatalf("%s: status = %d (%s)", name, got.status, got.body)
		}
		if after := e.state().ModelKeys; len(after) != 1 || after[0] != before[0] {
			t.Fatalf("%s: the record changed: %+v -> %+v", name, before, after)
		}
		if entries := e.audit.of(coreaudit.ActionDaytonaModelKeyUpdate); entries[len(entries)-1].OK {
			t.Fatalf("%s: the failure was audited as a success", name)
		}
	}

	e.fake.Inject(daytonatest.Fault{Method: http.MethodDelete, Path: "/secrets/*", Status: 503})
	e.call(admin, http.MethodDelete, modelKeyRoute("anthropic"), nil).want(t, 502)
	if _, _, found := e.fake.Secret(e.secretName("anthropic")); !found || len(e.state().ModelKeys) != 1 {
		t.Fatal("a failed delete forgot the record")
	}
	e.call(admin, http.MethodDelete, modelKeyRoute("anthropic"), nil).want(t, 204)

	e.fake.Inject(daytonatest.Fault{Method: http.MethodPut, Path: "/secrets/*", Status: 401})
	e.putKey(admin, "openai", keyTwo).want(t, 502)
	if len(e.state().ModelKeys) != 0 {
		t.Fatalf("a refused first write left a record: %+v", e.state().ModelKeys)
	}
	var proof []string
	for _, r := range e.audit.all() {
		proof = append(proof, r.Error)
	}
	for _, text := range proof {
		if strings.Contains(text, keyTwo) {
			t.Fatalf("an audit error holds the key: %q", text)
		}
	}
}

// Only a manager of the connection may use the routes, and a refusal is
// recorded and sends nothing to Daytona.
func TestModelKeyRoutesNeedTheConnectionPermission(t *testing.T) {
	e := newEnv(t)
	e.putKey(admin, "anthropic", keyOne).want(t, 200)
	before := len(e.fake.Requests())
	for _, user := range []string{alice, viewer, manager, carol} {
		e.putKey(user, "anthropic", keyTwo).want(t, 403)
		e.call(user, http.MethodDelete, modelKeyRoute("anthropic"), nil).want(t, 403)
		e.call(user, http.MethodPost, daytona.HostKeyConfirmRoute, map[string]any{"host": gatewayHost, "port": 22, "fingerprint": "SHA256:x"}).want(t, 403)
	}
	e.call("", http.MethodPut, modelKeyRoute("anthropic"), map[string]string{"apiKey": keyTwo}).want(t, 401)
	if len(e.fake.Requests()) != before {
		t.Fatal("a refused request reached Daytona")
	}
	for action, name := range map[string]string{
		coreaudit.ActionDaytonaModelKeyUpdate:    "anthropic",
		coreaudit.ActionDaytonaModelKeyDelete:    "anthropic",
		coreaudit.ActionDaytonaSSHHostKeyConfirm: "127.0.0.1:22",
	} {
		denied := 0
		for _, entry := range e.audit.of(action) {
			if !entry.OK && entry.Target.Name == name {
				denied++
			}
		}
		if denied != 4 {
			t.Fatalf("%s: %d refusals recorded, want 4", action, denied)
		}
	}
	if value, _, _ := e.fake.Secret(e.secretName("anthropic")); value != keyOne {
		t.Fatal("a refused request changed the secret")
	}
}

// Setting or removing a key needs the secret permissions of the Daytona key,
// and says which are missing.
func TestModelKeyNeedsDaytonaPermissions(t *testing.T) {
	e := newEnv(t)
	e.putKey(admin, "anthropic", keyOne).want(t, 200)
	e.fake.SetPermissions(daytonatest.ReadSandboxes, daytonatest.WriteSandboxes, daytonatest.DeleteSandboxes, daytonatest.ReadImages, daytonatest.ReadSecrets)
	before := len(e.fake.Requests())
	got := e.putKey(admin, "anthropic", keyTwo).want(t, 400)
	if !strings.Contains(string(got.body), "write:secrets") || strings.Contains(string(got.body), "read:secrets") {
		t.Fatalf("body = %s, want it to name write:secrets only", got.body)
	}
	got = e.call(admin, http.MethodDelete, modelKeyRoute("anthropic"), nil).want(t, 400)
	if !strings.Contains(string(got.body), "delete:secrets") {
		t.Fatalf("body = %s, want it to name delete:secrets", got.body)
	}
	for _, r := range e.fake.Requests()[before:] {
		if strings.HasPrefix(r.Path, "/secrets") {
			t.Fatalf("a secret request went out without the permission: %s %s", r.Method, r.Path)
		}
	}
	e.fake.SetPermissions(daytonatest.ReadSandboxes, daytonatest.WriteSandboxes, daytonatest.DeleteSandboxes, daytonatest.ReadImages)
	got = e.putKey(admin, "anthropic", keyTwo).want(t, 400)
	if !strings.Contains(string(got.body), "read:secrets, write:secrets") {
		t.Fatalf("body = %s, want both missing permissions", got.body)
	}
}

// Keys are kept per Daytona project: another project does not see them, and
// they are found again when the first project is connected again.
func TestModelKeysOfTwoProjectsStayApart(t *testing.T) {
	e := newEnv(t)
	e.putKey(admin, "anthropic", keyOne).want(t, 200)
	other := daytonatest.New(daytonatest.Options{ProjectID: "11111111-2222-4333-8444-555555555555", Key: "other-project-key-1"})
	evidence.secret("other-project-key-1")
	otherServer := newServer(t, other)
	home := e.daytona.URL

	e.call(admin, http.MethodPut, daytona.ConnectionRoute, map[string]string{"apiUrl": otherServer.URL, "apiKey": "other-project-key-1"}).want(t, 200)
	if keys := connection(t, e).ModelKeys; keys[0].KeySet || keys[1].KeySet {
		t.Fatalf("another project shows the keys %+v", keys)
	}
	e.putKey(admin, "anthropic", keyTwo).want(t, 200)
	if value, _, _ := other.Secret(e.secretName("anthropic")); value != keyTwo {
		t.Fatalf("the other project holds %q", value)
	}
	if len(e.state().ModelKeys) != 2 {
		t.Fatalf("model keys = %+v, want one per project", e.state().ModelKeys)
	}
	e.call(admin, http.MethodDelete, modelKeyRoute("anthropic"), nil).want(t, 204)
	if _, _, found := other.Secret(e.secretName("anthropic")); found || len(e.state().ModelKeys) != 1 {
		t.Fatalf("the delete reached further than its project: %+v", e.state().ModelKeys)
	}

	e.call(admin, http.MethodPut, daytona.ConnectionRoute, map[string]string{"apiUrl": home, "apiKey": daytonatest.DefaultKey}).want(t, 200)
	if keys := connection(t, e).ModelKeys; !keys[0].KeySet || keys[0].KeyHint != "1234" {
		t.Fatalf("the first project's key was lost: %+v", keys)
	}
}

// Removing the connection first deletes the secrets of the model keys, always
// disconnects, and names the secrets Daytona did not confirm deleted. Their
// records stay, so connecting the same project again finds them.
func TestRemovingTheConnectionDeletesTheSecretsItCan(t *testing.T) {
	e := newEnv(t)
	e.putKey(admin, "anthropic", keyOne).want(t, 200)
	e.putKey(admin, "openai", keyTwo).want(t, 200)
	refused := e.secretName("openai")
	e.fake.Inject(daytonatest.Fault{Method: http.MethodDelete, Path: "/secrets/" + refused, Status: 503, Count: 1000})
	var result daytona.Disconnection
	e.call(admin, http.MethodDelete, daytona.ConnectionRoute, nil).want(t, 200).into(t, &result)
	e.fake.ClearFaults()
	if len(result.RemainingSecrets) != 1 || result.RemainingSecrets[0] != refused {
		t.Fatalf("remaining = %v, want [%s]", result.RemainingSecrets, refused)
	}
	if _, _, found := e.fake.Secret(e.secretName("anthropic")); found {
		t.Fatal("the deletable secret survived")
	}
	if _, _, found := e.fake.Secret(refused); !found {
		t.Fatal("the refused secret vanished")
	}
	if keys := e.state().ModelKeys; len(keys) != 1 || keys[0].Provider != "openai" {
		t.Fatalf("records = %+v, want only the remaining one", keys)
	}
	if got := e.call(admin, http.MethodGet, daytona.ConnectionRoute, nil).want(t, 200); strings.Contains(string(got.body), `"keySet":true`) {
		t.Fatalf("a removed connection reports keys: %s", got.body)
	}
	e.connect()
	if keys := connection(t, e).ModelKeys; keys[0].KeySet || !keys[1].KeySet || keys[1].KeyHint != "5678" {
		t.Fatalf("after reconnecting: %+v", keys)
	}
	if n := len(e.audit.of(coreaudit.ActionDaytonaConnectionDelete)); n != 1 {
		t.Fatalf("%d connection delete entries, want 1", n)
	}
}

// With Daytona down, disconnecting still succeeds, names every secret, and
// does not wait long.
func TestRemovingTheConnectionWithDaytonaDown(t *testing.T) {
	e := newEnv(t)
	e.putKey(admin, "anthropic", keyOne).want(t, 200)
	e.putKey(admin, "openai", keyTwo).want(t, 200)
	e.daytona.Close()
	started := time.Now()
	var result daytona.Disconnection
	e.call(admin, http.MethodDelete, daytona.ConnectionRoute, nil).want(t, 200).into(t, &result)
	if time.Since(started) > daytona.MutationTimeout || len(result.RemainingSecrets) != 2 {
		t.Fatalf("took %v, remaining %v", time.Since(started), result.RemainingSecrets)
	}
	if _, ok, _ := e.store.Connection(context.Background()); ok || len(e.state().ModelKeys) != 2 {
		t.Fatalf("connection kept: %v, records %+v", ok, e.state().ModelKeys)
	}
	var none daytona.Disconnection
	e.call(admin, http.MethodDelete, daytona.ConnectionRoute, nil).want(t, 200).into(t, &none)
	if none.RemainingSecrets == nil || len(none.RemainingSecrets) != 0 {
		t.Fatalf("an unconnected delete answered %+v", none)
	}
}

// Secrets left after a disconnect count as set only when the same Daytona
// project is connected again, and another project never touches them.
func TestRemainingSecretsBelongToTheirProject(t *testing.T) {
	e := newEnv(t)
	e.putKey(admin, "anthropic", keyOne).want(t, 200)
	name := e.secretName("anthropic")
	e.fake.Inject(daytonatest.Fault{Method: http.MethodDelete, Path: "/secrets/" + name, Status: 503, Count: 1000})
	e.call(admin, http.MethodDelete, daytona.ConnectionRoute, nil).want(t, 200)
	e.fake.ClearFaults()
	home := e.daytona.URL

	other := daytonatest.New(daytonatest.Options{ProjectID: "11111111-2222-4333-8444-555555555555", Key: "project-b-key-123"})
	evidence.secret("project-b-key-123")
	otherServer := newServer(t, other)
	e.call(admin, http.MethodPut, daytona.ConnectionRoute, map[string]string{"apiUrl": otherServer.URL, "apiKey": "project-b-key-123"}).want(t, 200)
	if keys := connection(t, e).ModelKeys; keys[0].KeySet {
		t.Fatalf("project B shows project A's key: %+v", keys)
	}
	e.call(admin, http.MethodDelete, modelKeyRoute("anthropic"), nil).want(t, 204)
	if keys := e.state().ModelKeys; len(keys) != 1 {
		t.Fatalf("project B's delete touched project A's record: %+v", keys)
	}
	if _, _, found := e.fake.Secret(name); !found {
		t.Fatal("project B's delete reached project A's secret")
	}
	e.call(admin, http.MethodPut, daytona.ConnectionRoute, map[string]string{"apiUrl": home, "apiKey": daytonatest.DefaultKey}).want(t, 200)
	if keys := connection(t, e).ModelKeys; !keys[0].KeySet || keys[0].KeyHint != "1234" {
		t.Fatalf("project A's key was not found again: %+v", keys)
	}
}

// A key is saved whole or not at all against a connection change, whichever
// comes first: afterwards Daytona holds a secret exactly when Remote has a
// record of it.
func TestModelKeyAndDisconnectNeverLeaveAnUnrecordedSecret(t *testing.T) {
	for i := 0; i < 15; i++ {
		e := newEnv(t)
		var group sync.WaitGroup
		group.Add(2)
		go func() { defer group.Done(); e.putKey(admin, "anthropic", keyOne) }()
		go func() { defer group.Done(); e.call(admin, http.MethodDelete, daytona.ConnectionRoute, nil) }()
		group.Wait()
		_, _, found := e.fake.Secret(e.secretName("anthropic"))
		if recorded := len(e.state().ModelKeys) == 1; found != recorded {
			t.Fatalf("round %d: Daytona holds the secret %v, Remote has a record %v", i, found, recorded)
		}
	}
}

// A sandbox of this installation that uses the key is detached from it, with
// every other attachment kept under its variable, and the key is deleted.
func TestRemovingAKeyDetachesItFromOwnSandboxes(t *testing.T) {
	e := newEnv(t)
	e.putKey(admin, "anthropic", keyOne).want(t, 200)
	name := e.secretName("anthropic")
	other := "PLAIN_TOKEN"
	e.viaDaytonaSecret(other, "plain-token-value", "unrelated")
	mine, second := e.made(alice, "uses-key"), e.made(bob, "also-uses-it")
	for _, id := range []string{mine.ID, second.ID} {
		if err := e.fake.Attach(id, other, "MY_ENV"); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.fake.Attach(mine.ID, name, "ANTHROPIC_API_KEY"); err != nil {
		t.Fatal(err)
	}
	e.call(admin, http.MethodDelete, modelKeyRoute("anthropic"), nil).want(t, 204)
	if _, _, found := e.fake.Secret(name); found || len(e.state().ModelKeys) != 0 {
		t.Fatalf("the key survived: %+v", e.state().ModelKeys)
	}
	if got := e.fake.Attachments(mine.ID); len(got) != 1 || got[other] != "MY_ENV" {
		t.Fatalf("attachments = %v, want only the other secret under its variable", got)
	}
	if got := e.fake.Attachments(second.ID); len(got) != 1 || got[other] != "MY_ENV" {
		t.Fatalf("an untouched sandbox changed: %v", got)
	}
}

// A sandbox Remote did not create keeps the key in use: the delete is refused
// with 409 and the record stays, and works once that sandbox is gone.
func TestAForeignSandboxKeepsTheKeyInUse(t *testing.T) {
	e := newEnv(t)
	e.putKey(admin, "openai", keyOne).want(t, 200)
	name := e.secretName("openai")
	foreign := e.fake.Seed("foreign", map[string]string{"x": "y"})
	if err := e.fake.Attach(foreign, name, ""); err != nil {
		t.Fatal(err)
	}
	got := e.call(admin, http.MethodDelete, modelKeyRoute("openai"), nil).want(t, 409)
	if !strings.Contains(string(got.body), "still uses this key") {
		t.Fatalf("body = %s", got.body)
	}
	if _, _, found := e.fake.Secret(name); !found || len(e.state().ModelKeys) != 1 {
		t.Fatal("the key or its record was lost")
	}
	if len(e.fake.Attachments(foreign)) != 1 {
		t.Fatal("a foreign sandbox was changed")
	}
	e.fake.Remove(foreign)
	e.call(admin, http.MethodDelete, modelKeyRoute("openai"), nil).want(t, 204)
	if _, _, found := e.fake.Secret(name); found || len(e.state().ModelKeys) != 0 {
		t.Fatal("the retry did not delete the key")
	}
}

// A stale token on a detach is read again once; a second change meanwhile is
// reported.
func TestDetachRetriesOnceOnAStaleRevision(t *testing.T) {
	e := newEnv(t)
	e.putKey(admin, "anthropic", keyOne).want(t, 200)
	name := e.secretName("anthropic")
	mine := e.made(alice, "racing")
	if err := e.fake.Attach(mine.ID, name, ""); err != nil {
		t.Fatal(err)
	}
	stale := daytonatest.Fault{Method: http.MethodPut, Path: "/sandboxes/" + mine.ID + "/secrets", Status: 412, Code: "STALE_SECRETS_REVISION"}
	e.fake.Inject(stale)
	e.call(admin, http.MethodDelete, modelKeyRoute("anthropic"), nil).want(t, 204)
	e.putKey(admin, "anthropic", keyOne).want(t, 200)
	if err := e.fake.Attach(mine.ID, name, ""); err != nil {
		t.Fatal(err)
	}
	stale.Count = 2
	e.fake.Inject(stale)
	e.call(admin, http.MethodDelete, modelKeyRoute("anthropic"), nil).want(t, 409)
	e.fake.ClearFaults()
	if len(e.state().ModelKeys) != 1 {
		t.Fatal("the record was forgotten")
	}
}

// A secret of Remote's name that Remote did not create is never replaced,
// deleted, or listed as set.
func TestASecretRemoteDidNotCreateIsLeftAlone(t *testing.T) {
	e := newEnv(t)
	name := e.secretName("anthropic")
	e.viaDaytonaSecret(name, "someone-elses-value", "Somebody's own secret")
	puts := func() int {
		count := 0
		for _, r := range e.fake.Requests() {
			if r.Path == "/secrets/"+name && r.Method != http.MethodGet {
				count++
			}
		}
		return count
	}
	before := puts()
	got := e.putKey(admin, "anthropic", keyOne).want(t, 409)
	if !strings.Contains(string(got.body), "was not created by Remote") {
		t.Fatalf("body = %s", got.body)
	}
	e.call(admin, http.MethodDelete, modelKeyRoute("anthropic"), nil).want(t, 409)
	if value, _, _ := e.fake.Secret(name); value != "someone-elses-value" || len(e.state().ModelKeys) != 0 || puts() != before {
		t.Fatalf("the secret changed: %q, records %+v", value, e.state().ModelKeys)
	}
	e.call(admin, http.MethodDelete, daytona.ConnectionRoute, nil).want(t, 200)
	if _, _, found := e.fake.Secret(name); !found {
		t.Fatal("disconnecting deleted a foreign secret")
	}
}

// A create-only write that loses a race to someone else's secret is the same
// refusal, and a key of ours is replaced in place.
func TestLosingTheCreateRaceIsTheSameRefusal(t *testing.T) {
	e := newEnv(t)
	e.fake.Inject(daytonatest.Fault{Method: http.MethodPut, Path: "/secrets/*", Status: 412, Code: "SECRET_ALREADY_EXISTS"})
	got := e.putKey(admin, "openai", keyOne).want(t, 409)
	if !strings.Contains(string(got.body), "was not created by Remote") || strings.Contains(string(got.body), "SECRET_ALREADY_EXISTS") {
		t.Fatalf("body = %s", got.body)
	}
	if len(e.state().ModelKeys) != 0 {
		t.Fatal("a record was made")
	}
	e.putKey(admin, "openai", keyOne).want(t, 200)
	e.putKey(admin, "openai", keyTwo).want(t, 200)
	if value, _, _ := e.fake.Secret(e.secretName("openai")); value != keyTwo {
		t.Fatalf("value = %q", value)
	}
}

// Confirming reads the live key, not the one cached for a minute, and records
// what it read.
func TestConfirmingReadsTheLiveKeyAndRecordsIt(t *testing.T) {
	e, gateway := gatewayEnv(t)
	old := shownKeys(t, e)[0].Fingerprint
	gateway.rotate()
	e.call(admin, http.MethodPost, daytona.HostKeyConfirmRoute, confirmation(gateway, old)).want(t, 409)
	keys := shownKeys(t, e)
	if len(keys) != 1 || keys[0].Fingerprint != gateway.fingerprint() || keys[0].Status != daytona.HostKeyPending {
		t.Fatalf("keys = %+v, want the new key from the confirm's own read", keys)
	}
}

// viaDaytonaSecret writes a secret straight to Daytona, as someone else would.
func (e *env) viaDaytonaSecret(name, value, description string) {
	e.t.Helper()
	body, _ := json.Marshal(map[string]any{"value": value, "allowed_domains": []string{"api.example.com"}, "description": description})
	request, err := http.NewRequest(http.MethodPut, e.daytona.URL+"/secrets/"+name, bytes.NewReader(body))
	if err != nil {
		e.t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+daytonatest.DefaultKey)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		e.t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != 201 {
		e.t.Fatalf("writing %s = %d", name, response.StatusCode)
	}
}

// A state file written before model keys, host keys, and the project secrets
// limit existed loads, with those empty, and keeps working.
func TestAnOldStateFileLoads(t *testing.T) {
	e := newEnv(t)
	file := filepath.Join(e.dir, daytona.DataDirectory, daytona.StateFile)
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var old map[string]any
	if err := json.Unmarshal(raw, &old); err != nil {
		t.Fatal(err)
	}
	delete(old, "modelKeys")
	delete(old, "hostKeys")
	delete(old["limits"].(map[string]any), "sendProjectSecrets")
	raw, _ = json.Marshal(old)
	if err := os.WriteFile(file, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	state, err := e.store.State(context.Background())
	if err != nil || state.ModelKeys == nil || state.HostKeys == nil || len(state.ModelKeys)+len(state.HostKeys) != 0 || state.Limits.SendProjectSecrets {
		t.Fatalf("state = %+v, %v", state, err)
	}
	info := connection(t, e)
	if len(info.ModelKeys) != 2 || info.SSHHostKeys == nil {
		t.Fatalf("connection = %+v", info)
	}
	e.putKey(admin, "anthropic", keyOne).want(t, 200)
}

// The project secrets limit is off by default and saved when set.
func TestSendProjectSecretsLimit(t *testing.T) {
	e := newEnv(t)
	var limits daytona.Limits
	e.call(admin, http.MethodGet, daytona.LimitsRoute, nil).want(t, 200).into(t, &limits)
	if limits.SendProjectSecrets || !strings.Contains(string(e.call(admin, http.MethodGet, daytona.LimitsRoute, nil).body), `"sendProjectSecrets":false`) {
		t.Fatalf("limits = %+v", limits)
	}
	limits.SendProjectSecrets = true
	e.call(admin, http.MethodPut, daytona.LimitsRoute, limits).want(t, 200)
	if !e.state().Limits.SendProjectSecrets {
		t.Fatal("the limit was not saved")
	}
}

// secretFound reports whether the fake Daytona holds the secret.
func secretFound(e *env, name string) bool {
	_, _, found := e.fake.Secret(name)
	return found
}

// A set whose answer was lost may have created the secret. Remote notes it
// without reporting a key, and disconnecting looks for the secret.
func TestLostAnswerIsRememberedForDisconnect(t *testing.T) {
	for _, refuse := range []bool{true, false} {
		e := newEnv(t)
		name := e.secretName("anthropic")
		e.fake.Inject(daytonatest.Fault{Method: http.MethodPut, Path: "/secrets/*", Mode: daytonatest.Drop, Count: 1000})
		e.putKey(admin, "anthropic", keyOne).want(t, 502)
		e.fake.ClearFaults()
		if keys := e.state().ModelKeys; len(keys) != 1 || !keys[0].Unconfirmed || keys[0].KeyHint != "" {
			t.Fatalf("records = %+v", keys)
		}
		if info := connection(t, e).ModelKeys[0]; info.KeySet || info.KeyHint != "" {
			t.Fatalf("the connection reports %+v", info)
		}
		if refuse {
			e.fake.Inject(daytonatest.Fault{Method: http.MethodDelete, Path: "/secrets/*", Status: 503, Count: 1000})
		}
		var out daytona.Disconnection
		e.call(admin, "DELETE", daytona.ConnectionRoute, nil).want(t, 200).into(t, &out)
		e.fake.ClearFaults()
		if refuse {
			if len(out.RemainingSecrets) != 1 || out.RemainingSecrets[0] != name || !secretFound(e, name) {
				t.Fatalf("remaining = %v, found %v", out.RemainingSecrets, secretFound(e, name))
			}
		} else if len(out.RemainingSecrets) != 0 || secretFound(e, name) {
			t.Fatalf("remaining = %v, found %v", out.RemainingSecrets, secretFound(e, name))
		}
	}
}
