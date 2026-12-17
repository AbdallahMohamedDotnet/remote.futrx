package tests

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
)

// agentFixture leaves lifecycle, keys and authorization on the real adapter.
// Only installing the CLI and issuing its SSH grant are simulated here.
type agentFixture struct {
	service.Remote
	gateway *sshServer
	runs    int
}

func (a *agentFixture) PrepareAgent(_ context.Context, _ daytona.Connection, _ string, spec daytona.AgentSetup) (daytona.AgentTarget, error) {
	if a.runs == 0 {
		spec.Progress("cloning")
		spec.Progress("installing")
	}
	a.runs++
	return daytona.AgentTarget{Host: gatewayHost, Port: a.gateway.port(), User: "fixture"}, nil
}

func TestChatSandboxContinuity(t *testing.T) {
	gateway := newSSHServer(t, newSigner(t))
	fixture := &agentFixture{gateway: gateway}
	e := newEnv(t, withGateway(gateway), func(cfg *settings) {
		cfg.remote = func(r service.Remote) service.Remote { fixture.Remote = r; return fixture }
	})
	e.svc.SetChatSources(service.ChatSources{
		Installed: func(context.Context, string) bool { return true },
		Admin:     e.people.IsAdmin,
		Plan: func(context.Context, coreaccess.Caller, string, string, daytona.Limits) (service.ChatPlan, error) {
			return service.ChatPlan{Providers: []string{"claude", "codex"}, CPU: 1, Memory: 2, Disk: 4}, nil
		},
		Member: func(_ context.Context, _ project.ID, email string) (bool, error) {
			return email == alice || email == bob, nil
		},
		Provider: func(id string) string {
			if id == "claude" {
				return daytona.ProviderAnthropic
			}
			return ""
		},
		Inspect: func(_ context.Context, _ string) (daytona.Repository, error) {
			return daytona.Repository{Origin: "https://example.org/demo", Commit: "abc"}, nil
		},
	})
	url := daytona.ChatOptionsRoute + "?projectId=" + projectA
	e.call(carol, http.MethodGet, url, nil).want(t, 404)
	var options daytona.ChatOptions
	e.call(alice, http.MethodGet, url, nil).want(t, 200).into(t, &options)
	if options.Available || options.Repository.Origin != "" || len(options.Providers) > 0 {
		t.Fatal("repository leaked")
	}
	e.grantProject(alice, daytona.PermissionChatsRun, projectA)
	e.putKey(admin, "anthropic", keyOne).want(t, 200)
	if _, err := e.svc.AuthorizeChat(e.ctx(alice), e.caller(alice), projectA, "claude"); !errors.Is(err, daytona.ErrHostKeyMismatch) {
		t.Fatalf("unconfirmed gateway: %v", err)
	}
	e.call(admin, http.MethodPost, daytona.HostKeyConfirmRoute, confirmation(gateway, gateway.fingerprint())).want(t, 200)
	e.call(alice, http.MethodGet, url, nil).want(t, 200).into(t, &options)
	if !options.Available || options.Repository.Commit != "abc" || options.SendsProjectSecrets {
		t.Fatalf("options %+v", options)
	}
	if _, err := e.svc.AuthorizeChat(e.ctx(alice), e.caller(alice), projectA, "kimi"); !errors.Is(err, daytona.ErrInvalid) {
		t.Fatalf("unsupported harness: %v", err)
	}
	var steps []string
	var id string
	turn := service.Turn{ProjectID: projectA, ChatID: "demo", Setup: daytona.AgentSetup{Provider: "claude"}, Bind: func(_ context.Context, value string) error { id = value; e.fake.Advance(time.Minute); return nil }, Report: func(step, _ string) { steps = append(steps, step) }}
	target, err := e.svc.PrepareTurn(e.ctx(alice), turn)
	if err != nil {
		t.Fatal(err)
	}
	if id == "" || target.HostKey == "" || target.SendSecrets || e.fake.Attachments(id)[e.secretName("anthropic")] != "ANTHROPIC_API_KEY" || !slices.Equal(steps, []string{"creating", "cloning", "installing", "ready"}) {
		t.Fatalf("binding %s, progress %v", id, steps)
	}
	turn.SandboxID = id
	steps = nil
	if _, err = e.svc.PrepareTurn(e.ctx(alice), turn); err != nil || len(steps) != 0 || len(e.records()) != 1 {
		t.Fatalf("reopen %v %v", steps, err)
	}
	e.grantProject(bob, daytona.PermissionChatsRun, projectA)
	if _, err = e.svc.PrepareTurn(e.ctx(bob), turn); err == nil {
		t.Fatal("foreign sandbox")
	}
	unbound := turn
	unbound.SandboxID = ""
	if _, err = e.svc.PrepareTurn(e.ctx(bob), unbound); !errors.Is(err, daytona.ErrIdempotencyConflict) || len(e.records()) != 1 {
		t.Fatalf("another user duplicated an unbound sandbox: %v", err)
	}
	e.denyProject(alice, daytona.PermissionChatsRun, projectA)
	if _, err = e.svc.PrepareTurn(e.ctx(alice), turn); !errors.Is(err, daytona.ErrForbidden) {
		t.Fatal("revocation ignored")
	}
	e.fake.Remove(id)
	if _, err = e.svc.PrepareTurn(e.ctx(admin), turn); !errors.Is(err, daytona.ErrNotFound) || fixture.runs != 2 {
		t.Fatalf("missing sandbox replaced: %v", err)
	}
}
