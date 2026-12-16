package tests

import (
	"bytes"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
)

// Request bodies are read strictly: known fields only, one object, bounded.
func TestRequestBodiesAreReadStrictly(t *testing.T) {
	e := newEnv(t)
	valid := `{"name":"strict","cpu":1,"memoryGiB":1,"diskGiB":1}`
	for name, body := range map[string]string{
		"unknown field": `{"name":"strict","cpu":1,"memoryGiB":1,"diskGiB":1,"extra":true}`,
		"trailing data": valid + ` {}`,
		"not an object": `[1]`,
		"wrong type":    `{"name":5}`,
		"empty":         ``,
		"too large":     `{"name":"` + strings.Repeat("a", daytona.MaxRequestBytes) + `"}`,
	} {
		t.Run(name, func(t *testing.T) {
			e.call(alice, "POST", daytona.SandboxesRoute, []byte(body)).want(t, 400)
		})
	}
	e.call(admin, "PUT", daytona.LimitsRoute, []byte(`{"enabled":true,"surprise":1}`)).want(t, 400)
	e.call(admin, "PUT", daytona.ConnectionRoute, []byte(`{"apiKey":"x","surprise":1}`)).want(t, 400)
	e.call(alice, "POST", daytona.SandboxesRoute, []byte(valid)).want(t, 201)
}

// Reads are never cached, lists are never null, and every limit list is [].
func TestResponseShapes(t *testing.T) {
	e := newEnv(t)
	for _, route := range []string{daytona.StatusRoute, daytona.SandboxesRoute} {
		got := e.call(alice, "GET", route, nil).want(t, 200)
		if got.header.Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: Cache-Control = %q", route, got.header.Get("Cache-Control"))
		}
	}
	empty := e.call(alice, "GET", daytona.SandboxesRoute, nil).want(t, 200)
	if !bytes.Contains(empty.body, []byte(`"sandboxes":[]`)) {
		t.Fatalf("empty list = %s", empty.body)
	}
	limits := e.call(admin, "GET", daytona.LimitsRoute, nil).want(t, 200)
	for _, field := range []string{`"allowedImages":[]`, `"allowDomains":[]`, `"allowCidrs":[]`} {
		if !bytes.Contains(limits.body, []byte(field)) {
			t.Fatalf("limits = %s, missing %s", limits.body, field)
		}
	}
	var made daytona.Sandbox
	e.create(alice, "shape").want(t, 201).into(t, &made)
	if made.State != daytona.StateStarted || made.Actions == nil || !made.Owned || !made.Managed || made.OwnerEmail != alice {
		t.Fatalf("sandbox = %+v", made)
	}
	var stopped daytona.Sandbox
	e.call(alice, "POST", path(made.ID, "stop"), nil).want(t, 200).into(t, &stopped)
	if stopped.State != daytona.StateStopped {
		t.Fatalf("stopped = %+v", stopped)
	}
	e.call(alice, "POST", path(made.ID, "start"), nil).want(t, 200)
	e.call(alice, "POST", path(made.ID, "pause"), nil).want(t, 200)
	e.call(alice, "POST", path(made.ID, "resume"), nil).want(t, 200)
	e.call(alice, "DELETE", path(made.ID), nil).want(t, 204)
	e.call(alice, "GET", path(made.ID), nil).want(t, 404)
}

// Limits are replaced as a whole and checked.
func TestLimitsAreValidated(t *testing.T) {
	e := newEnv(t)
	invalid := []func(*daytona.Limits){
		func(l *daytona.Limits) { l.MaxSandboxesPerUser = 0 },
		func(l *daytona.Limits) { l.MaxCPU = 0.7 },
		func(l *daytona.Limits) { l.IdleMinutes = 0 },
		func(l *daytona.Limits) { l.IdleMinutes = 1441 },
		func(l *daytona.Limits) { l.Network.AllowDomains = []string{"example.com"} },
		func(l *daytona.Limits) {
			l.Network = daytona.NetworkPolicy{BlockAll: true, AllowDomains: []string{"not a domain"}}
		},
		func(l *daytona.Limits) {
			l.Network = daytona.NetworkPolicy{BlockAll: true, AllowCIDRs: []string{"10.0.0.0/99"}}
		},
		func(l *daytona.Limits) { l.AllowedImages = []string{"a", "a"} },
	}
	for i, change := range invalid {
		limits := daytona.DefaultLimits()
		change(&limits)
		e.call(admin, "PUT", daytona.LimitsRoute, limits).want(t, 400)
		if t.Failed() {
			t.Fatalf("case %d was accepted", i)
		}
	}
	limits := daytona.DefaultLimits()
	limits.Network = daytona.NetworkPolicy{BlockAll: true, AllowDomains: []string{"*.example.com", "api.example.org"}, AllowCIDRs: []string{"10.0.0.0/8"}}
	e.call(admin, "PUT", daytona.LimitsRoute, limits).want(t, 200)
}

// An unexpected failure answers a plain 500 and is logged with its text,
// which comes from the module's own stores and holds no key.
func TestUnexpectedFailuresAreLoggedWithTheirText(t *testing.T) {
	hook := &hookStore{}
	e := newEnv(t, withStore(hook.wrap))
	hook.failState = errors.New("the disk is on fire")
	got := e.call(alice, "GET", daytona.SandboxesRoute, nil).want(t, http.StatusInternalServerError)
	if strings.Contains(string(got.body), "fire") || !strings.Contains(string(got.body), "internal error") {
		t.Fatalf("body = %s", got.body)
	}
	if !evidence.has("the disk is on fire") {
		t.Fatal("the failure was not logged with its text")
	}
}
