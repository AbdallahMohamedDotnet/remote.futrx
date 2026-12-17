// These tests run the native adapters over SSH with stand-in CLIs, not real model clients.
package tests

import (
	"context"
	"errors"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/claude"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/codex"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/runner"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
)

// forbiddenLogin panics on account access after catalog construction.
type forbiddenLogin struct {
	auth.AccountStore
	auth.AccountAuthorizer
}

func nativeRemoteProvider(t *testing.T, id service.ProviderID, deps module.BuildDependencies) service.Provider {
	t.Helper()
	factory := claude.NewFactory
	if id == service.ProviderCodex {
		factory = codex.NewFactory
	}
	f, err := factory(service.HostEnvironment{Home: t.TempDir(), Environ: func() []string { return []string{"ANTHROPIC_API_KEY=host-only", "OPENAI_API_KEY=host-only"} }})
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := module.NewCatalog(f)
	if err != nil {
		t.Fatal(err)
	}
	deps.CredentialSyncTimeout = time.Second
	deps.AccountAuthorizer = forbiddenLogin{}
	login := &forbiddenLogin{AccountStore: &memoryAccounts{sets: map[service.ProviderID]auth.AccountSet{}}}
	deps.Accounts = auth.NewAccountVault(login, login)
	runtime, err := catalog.Build(deps)
	if err != nil {
		t.Fatal(err)
	}
	login.AccountStore = nil
	return runtime.Lookup(id)
}

func TestNativeRemoteRefusesFallback(t *testing.T) {
	ctx := context.Background()
	deps := module.BuildDependencies{}
	req := service.RunRequest{Remote: true, ProjectID: "project", ConversationID: "chat", Prompt: "hello"}
	check := func(p service.Provider, req service.RunRequest, want error) {
		t.Helper()
		if err := p.Run(ctx, req, nil); !errors.Is(err, want) {
			t.Fatalf("got %v, want %v", err, want)
		}
	}
	check(nativeRemoteProvider(t, service.ProviderClaude, deps), req, runner.ErrRemoteNoProject)
	check(remoteNewProvider(t, false, true).provider, req, runner.ErrRemoteNoKey)
	ports := &remotePorts{}
	deps.Projects = &remoteProjects{}
	deps.Containers = ports.dependencies()
	p := nativeRemoteProvider(t, service.ProviderClaude, deps)
	check(p, req, service.ErrRemoteRequired)
	deps.RemoteHosts = &remoteResolver{}
	p = nativeRemoteProvider(t, service.ProviderClaude, deps)
	check(p, req, service.ErrRemoteRequired)
	check(p, service.RunRequest{Remote: true}, runner.ErrRemoteNoProject)
	check(p, service.RunRequest{Remote: true, AccountID: "host"}, runner.ErrRemoteAccount)
	check(p, service.RunRequest{Remote: true, RequireAccountHome: true}, runner.ErrRemoteAccountHome)
	if ports.calls.Load() != 0 {
		t.Fatal("container used")
	}
}

func TestNativeRemoteTurns(t *testing.T) {
	for _, id := range []service.ProviderID{service.ProviderClaude, service.ProviderCodex} {
		t.Run(string(id), func(t *testing.T) {
			rec := remoteMkdir(t)
			key, session := "ANTHROPIC_API_KEY", "remote-session"
			script := strings.Replace(remoteStandIn, "cat >", "case \"$*\" in *gone*) echo 'No conversation found with session ID: gone' >&2; exit 1;; esac\ncat >", 1)
			if id == service.ProviderCodex {
				key, session = "OPENAI_API_KEY", "thread-1"
				script = nativeCodexServer
			}
			// Capture every NUL-delimited launch payload before the shell exports it.
			server := remoteStartGatewayNoise(t, []string{"STANDIN_REC=" + rec, key + "=" + remotePlaceholder}, `
mapfile() {
  builtin mapfile "$@" < <(tee -a "$STANDIN_REC/payload")
}
`)
			installNativeCLI(t, server, string(id), script)
			releases := 0
			server.host.Release = func() { releases++ }
			resolver := &remoteResolver{host: &server.host}
			ports := &remotePorts{}
			projects := &remoteProjects{secrets: []service.ProjectSecret{{Key: key, Value: "host-only"}, {Key: "HOME", Value: "host-only"}, {Key: "PROJECT_SECRET", Value: "allowed"}}}
			p := nativeRemoteProvider(t, id, module.BuildDependencies{Projects: projects, RemoteHosts: resolver, Containers: ports.dependencies()})
			ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
			defer cancel()
			req := service.RunRequest{Remote: true, Provider: id, ProjectID: "project", ConversationID: "chat", Prompt: "hello", RuntimeEnv: map[string]string{"GRANT": "host-only"}}
			read := func(name string) string {
				data, err := os.ReadFile(filepath.Join(rec, name))
				if err != nil {
					t.Fatal(err)
				}
				return string(data)
			}
			for i := 0; i < 3; i++ {
				server.host.SendSecrets = i > 0
				if i > 0 {
					req.ResumeID = session
				}
				if i == 2 {
					req.Fork = true
					req.NativeCheckpoint = "boundary"
				}
				if err := p.Run(ctx, req, func(e service.Event) {
					if e.AccountID != "" {
						t.Error("unexpected account")
					}
				}); err != nil {
					t.Fatal(err)
				}
				env, args := read("env"), read("args")
				if !strings.Contains(env, key+"="+remotePlaceholder) || !strings.Contains(env, "HOME="+server.host.UserHome) || strings.Contains(env+args, "host-only") || strings.Contains(env, "PROJECT_SECRET=allowed") != (i > 0) {
					t.Fatal("wrong environment")
				}
				if id == service.ProviderCodex {
					requests := read("requests")
					if !strings.Contains(args, `model_provider="remote_openai"`) || !strings.Contains(args, `env_key="OPENAI_API_KEY"`) || !strings.Contains(requests, server.host.Workspace) || !strings.Contains(requests, []string{"thread/start", "thread/resume", "thread/fork"}[i]) || i == 2 && !strings.Contains(requests, `"lastTurnId":"boundary"`) {
						t.Fatal("wrong thread or model provider")
					}
				} else if i > 0 && !strings.Contains(args, "--resume\x00"+session) || i == 2 && (!strings.Contains(args, "--fork-session") || !strings.Contains(args, "--resume-session-at=boundary")) {
					t.Fatal("wrong Claude resume")
				}
			}
			req.Fork, req.NativeCheckpoint, req.ResumeID = false, "", "gone"
			if err := p.Run(ctx, req, nil); !errors.Is(err, service.ErrSessionNotFound) {
				t.Fatalf("missing session: %v", err)
			}
			wantReleases := 4
			if id == service.ProviderCodex {
				req.ContextOperation, req.Prompt, req.Fork = service.CompactContext, "", true
				if err := p.Run(ctx, req, nil); !errors.Is(err, service.ErrCompactionUnavailable) {
					t.Fatalf("missing compaction source: %v", err)
				}
				wantReleases++
				args := read("args")
				if !strings.Contains(args, "model_providers.remote_openai.capabilities.remote_compaction") || strings.Contains(args, "requires_openai_auth=true") {
					t.Fatal("compaction did not use the remote model key")
				}
			}
			if payload := read("payload"); !strings.Contains(payload, filepath.Join(server.host.UserHome, ".local", "bin", string(id))+"\x00") || !strings.Contains(payload, "PROJECT_SECRET=allowed") || strings.Contains(payload, "host-only") || strings.Contains(payload, key+"=") {
				t.Fatal("SSH payload contained host credentials or replaced the placeholder")
			}
			if releases != wantReleases || ports.calls.Load() != 0 {
				t.Fatal("lease leak or container used")
			}
			if _, err := os.Stat(filepath.Join(server.host.UserHome, ".codex", "auth.json")); !os.IsNotExist(err) {
				t.Fatal("unexpected auth file")
			}
		})
	}
}

// nativeCodexServer returns a distinct fork and lets the adapter verify its last turn.
const nativeCodexServer = `#!/bin/sh
rec=$STANDIN_REC
env > "$rec/env"
printf '%s\0' "$@" > "$rec/args"
thread=thread-1
while IFS= read -r line; do
  printf '%s\n' "$line" >> "$rec/requests"
  case "$line" in
    *'"method":"initialize"'*) echo '{"id":1,"result":{}}' ;;
    *'"thread/resume"'*gone*|*'"thread/fork"'*gone*) echo '{"id":2,"error":{"code":-32600,"message":"no rollout found for thread id gone"}}' ;;
    *'"thread/fork"'*)
      thread=child
      echo '{"id":2,"result":{"thread":{"id":"child"},"model":"m"}}' ;;
    *'"thread/turns/list"'*) echo '{"id":5,"result":{"data":[{"id":"boundary","status":"completed"}]}}' ;;
    *'"thread/start"'*|*'"thread/resume"'*) echo '{"id":2,"result":{"thread":{"id":"thread-1"},"model":"m"}}' ;;
    *'"turn/start"'*)
      echo '{"id":3,"result":{"turn":{"id":"turn-1","status":"inProgress"}}}'
      printf '{"method":"turn/completed","params":{"threadId":"%s","turn":{"id":"turn-1","status":"completed"}}}\n' "$thread" ;;
  esac
done
`

func TestNativeRemoteCancelReleasesMachine(t *testing.T) {
	rec := remoteMkdir(t)
	mark := strconv.Itoa(4000000 + rand.Intn(5000000))
	server := remoteStartGatewayWith(t, []string{"STANDIN_REC=" + rec, "STANDIN_MODE=hold", "STANDIN_MARK=" + mark})
	installNativeCLI(t, server, "claude", remoteStandIn)
	released := false
	server.host.Release = func() { released = true }
	p := nativeRemoteProvider(t, service.ProviderClaude, module.BuildDependencies{
		Projects: &remoteProjects{}, RemoteHosts: &remoteResolver{host: &server.host}, Containers: (&remotePorts{}).dependencies(),
	})
	before := remoteFolders()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- p.Run(ctx, service.RunRequest{Remote: true, ProjectID: "project", ConversationID: "chat", Prompt: "hold"}, nil)
	}()
	if !remoteWaitFor(30*time.Second, func() bool { return len(remoteProcessesWith(mark)) > 0 }) {
		t.Fatal("remote child did not start")
	}
	cancel()
	select {
	case <-done:
		if !released {
			t.Fatal("machine lease was not released")
		}
	case <-time.After(time.Minute):
		t.Fatal("remote cancellation stalled")
	}
	remoteExpectGone(t, mark, before)
}

func installNativeCLI(t *testing.T, server *remoteServer, binary, script string) {
	t.Helper()
	bin := filepath.Join(server.host.UserHome, ".local", "bin")
	if err := os.MkdirAll(bin, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, binary), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
}
