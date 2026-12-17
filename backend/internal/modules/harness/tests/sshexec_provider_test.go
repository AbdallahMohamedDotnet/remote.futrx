package tests

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/runner"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/withclaude"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/withcodex"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

// These tests run whole provider turns, built through catalog.Build with a
// RemoteHostResolver, against the in-process gateway, which runs commands
// on this machine. The real withclaude and withcodex vendors are used with
// a stand-in `claude` on the gateway's PATH: they prove the platform's side
// (what is sent, what is refused, what is cleaned up), not the real CLIs.

// remoteAPIKey is the key a test saves; it must never reach the machine.
const remoteAPIKey = "sk-remote-key-4c1f9e7a22d3b8"

// remotePlaceholder is what the sandbox itself holds in the key's variable.
const remotePlaceholder = "placeholder-from-the-sandbox"

// remoteStandIn is the `claude` of the stand-in machine. It records its
// environment, arguments, working folder, and input, then behaves as the
// run's STANDIN_MODE says: "gate" waits for a "go" file, "hold" waits
// forever with a child process named by STANDIN_MARK, "fail" exits with an
// error, and anything else completes the turn.
const remoteStandIn = `#!/bin/sh
rec=$STANDIN_REC
env > "$rec/env"
printf '%s\0' "$@" > "$rec/args"
pwd > "$rec/pwd"
cat > "$rec/stdin"
touch "$rec/started"
case "$STANDIN_MODE" in
  fail) echo "the stand-in failed" >&2; exit 3 ;;
  hold) sh -c 'sleep '"$STANDIN_MARK"'; :' "mark-$STANDIN_MARK" & wait ;;
  gate) n=0; while [ ! -e "$rec/go" ] && [ $n -lt 600 ]; do sleep 0.1; n=$((n+1)); done ;;
esac
printf '%s\n' '{"type":"system","subtype":"init","session_id":"remote-session","model":"m"}'
printf '%s\n' '{"type":"result","subtype":"success","is_error":false,"session_id":"remote-session","result":"done","usage":{"input_tokens":1}}'
`

// remoteStandInCodex is the `codex` of the stand-in machine: it records its
// environment and arguments, then plays an app server that completes the
// turn at once.
const remoteStandInCodex = `#!/bin/sh
rec=$STANDIN_REC
env > "$rec/env"
printf '%s\0' "$@" > "$rec/args"
touch "$rec/started"
while IFS= read -r line; do
  case "$line" in
    *'"method":"initialize"'*) printf '%s\n' '{"id":1,"result":{}}' ;;
    *'"method":"thread/start"'*) printf '%s\n' '{"id":2,"result":{"thread":{"id":"thread-1"},"model":"the vendor"}}' ;;
    *'"method":"turn/start"'*)
      printf '%s\n' '{"id":3,"result":{"turn":{"id":"turn-1","status":"inProgress"}}}'
      printf '%s\n' '{"method":"turn/completed","params":{"threadId":"thread-1","turn":{"id":"turn-1","status":"completed"}}}'
      ;;
  esac
done
`

// remoteResolver is a RemoteHostResolver that names one host, or fails.
type remoteResolver struct {
	host  *service.RemoteHost
	err   error
	calls atomic.Int64
}

// RemoteHost counts the call and returns the resolver's answer.
func (r *remoteResolver) RemoteHost(context.Context, service.ProjectPreparationRequest) (*service.RemoteHost, error) {
	r.calls.Add(1)
	return r.host, r.err
}

// remoteProjects resolves every project to a running container, with
// secrets, and counts how often one is started.
type remoteProjects struct {
	secrets []service.ProjectSecret
	started atomic.Int64
}

// Get returns project id with a running "project-container".
func (p *remoteProjects) Get(_ context.Context, id service.ProjectID) (service.Project, error) {
	return service.Project{ID: id, ContainerName: "project-container", Status: service.ProjectStatusRunning}, nil
}

// Start counts the call and returns the project.
func (p *remoteProjects) Start(ctx context.Context, id service.ProjectID) (service.Project, error) {
	p.started.Add(1)
	return p.Get(ctx, id)
}

// ListSecrets returns the project's secrets.
func (p *remoteProjects) ListSecrets(context.Context, service.ProjectID) ([]service.ProjectSecret, error) {
	return p.secrets, nil
}

// remotePorts are container provisioning ports that count their calls.
type remotePorts struct{ calls atomic.Int64 }

// remoteCLI, remoteCredentials, remoteWorkspace, remoteAssets, and
// remoteLifecycle are the five ports of remotePorts.
type (
	remoteCLI         struct{ *remotePorts }
	remoteCredentials struct{ *remotePorts }
	remoteWorkspace   struct{ *remotePorts }
	remoteAssets      struct{ *remotePorts }
	remoteLifecycle   struct{ *remotePorts }
)

// Ensure counts the CLI installation.
func (p remoteCLI) Ensure(context.Context, string, provisioning.CLISpec) error {
	p.calls.Add(1)
	return nil
}

// Ensure counts the credential seeding.
func (p remoteCredentials) Ensure(context.Context, string, provisioning.CredentialSpec) error {
	p.calls.Add(1)
	return nil
}

// SyncFromContainer counts the credential collection.
func (p remoteCredentials) SyncFromContainer(context.Context, string, provisioning.CredentialSpec) error {
	p.calls.Add(1)
	return nil
}

// EnsureSkillLinks counts the skill link preparation.
func (p remoteWorkspace) EnsureSkillLinks(context.Context, string) error {
	p.calls.Add(1)
	return nil
}

// Ensure counts the runtime asset publication.
func (p remoteAssets) Ensure(context.Context, string, []provisioning.RuntimeAsset) error {
	p.calls.Add(1)
	return nil
}

// EnsureBootAutostart counts the autostart setting.
func (p remoteLifecycle) EnsureBootAutostart(context.Context, string) error {
	p.calls.Add(1)
	return nil
}

// dependencies returns the ports as container dependencies.
func (p *remotePorts) dependencies() provisioning.ContainerDependencies {
	return provisioning.ContainerDependencies{
		CLI: remoteCLI{p}, Credentials: remoteCredentials{p}, Workspace: remoteWorkspace{p},
		RuntimeAssets: remoteAssets{p}, Lifecycle: remoteLifecycle{p},
	}
}

// remoteProvider is a built paired harness with the machine it may run on.
type remoteProvider struct {
	t        *testing.T
	provider service.Provider
	id       service.ProviderID
	server   *remoteServer
	accounts *pairedAccountStore
	rec      string
	resolver *remoteResolver
	projects *remoteProjects
	ports    *remotePorts
	// lxc is the folder the fake lxc of the harness's environment records
	// into: it has an "args" file once a container command ran.
	lxc string
}

// remoteNewProvider builds withclaude's first vendor, or withcodex's DeepSeek
// when codex is set, around fakes and a gateway whose sandbox has the
// stand-in `claude` and a placeholder in the key's variable. The provider
// has a RemoteHostResolver naming that sandbox only when withResolver is set.
func remoteNewProvider(t *testing.T, codex, withResolver bool) *remoteProvider {
	t.Helper()
	rp := &remoteProvider{t: t, projects: &remoteProjects{}, ports: &remotePorts{}, resolver: &remoteResolver{}}
	var factory module.Factory
	var err error
	if codex {
		env := withCodexNewEnv(t)
		rp.id, rp.lxc, rp.accounts = env.id(), env.lxc, env.accounts
		factory, err = withcodex.NewFactoryWithClient(env.vendor, nil)(pairedTestHost())
	} else {
		env := withClaudeNewEnv(t)
		rp.id, rp.lxc, rp.accounts = service.ProviderID("withclaude-"+env.vendor.ID), env.lxc, env.accounts
		factory, err = withclaude.NewFactoryWithClient(env.vendor, nil)(pairedTestHost())
	}
	if err != nil {
		t.Fatal(err)
	}
	rp.rec = remoteMkdir(t)
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(remoteStandIn), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "codex"), []byte(remoteStandInCodex), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	rp.server = remoteStartGatewayWith(t, []string{"ANTHROPIC_AUTH_TOKEN=" + remotePlaceholder, "STANDIN_REC=" + rp.rec})
	rp.resolver.host = &rp.server.host
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatal(err)
	}
	authorizer := &pairedAuthorizer{}
	dependencies := module.BuildDependencies{
		Projects: rp.projects, AccountAuthorizer: authorizer, APIKeys: &pairedKeyStore{},
		Accounts: auth.NewAccountVault(rp.accounts, authorizer), Containers: rp.ports.dependencies(),
	}
	if withResolver {
		dependencies.RemoteHosts = rp.resolver
	}
	runtime, err := catalog.Build(dependencies)
	if err != nil {
		t.Fatal(err)
	}
	binding, ok := runtime.AuthBinding(rp.id)
	if !ok {
		t.Fatal("no sign-in binding")
	}
	if err := binding.SetAPIKeyAccount(rp.ctx(), "Work", "", remoteAPIKey); err != nil {
		t.Fatal(err)
	}
	rp.provider = runtime.Lookup(rp.id)
	return rp
}

// ctx returns a context for the signed-in user.
func (rp *remoteProvider) ctx() context.Context {
	return rbac.ContextWithActor(context.Background(), rbac.UserActor("ana@example.com"))
}

// request returns a run request in a project, with the stand-in's mode and
// a project secret and a backend-issued variable to carry.
func (rp *remoteProvider) request(mode, mark string) service.RunRequest {
	return service.RunRequest{
		Provider: rp.id, ProjectID: "project", ConversationID: "chat", Prompt: "hello there",
		RuntimeEnv: map[string]string{"STANDIN_MODE": mode, "STANDIN_MARK": mark, "REMOTE_APPLICATION_GRANT": "short-lived-grant"},
	}
}

// started reports whether the stand-in ran.
func (rp *remoteProvider) started() bool {
	_, err := os.Stat(filepath.Join(rp.rec, "started"))
	return err == nil
}

// remoteAssetAdapter is an API-key harness whose launch places an asset at
// path.
type remoteAssetAdapter struct {
	runnerKeysAdapter
	path string
}

// Launch places the asset.
func (a remoteAssetAdapter) Launch(adapter.Run, adapter.LaunchContext) (adapter.LaunchSpec, error) {
	return adapter.LaunchSpec{Assets: []provisioning.RuntimeAsset{{Path: a.path, HashPath: a.path + ".hash", Content: []byte("rules")}}}, nil
}

// remoteLocalProblems returns where the needle is on this server's side now:
// in any process's command line or environment.
func remoteLocalProblems(needle string) []string {
	var found []string
	for _, kind := range []string{"cmdline", "environ"} {
		entries, _ := filepath.Glob("/proc/[0-9]*/" + kind)
		for _, entry := range entries {
			if data, err := os.ReadFile(entry); err == nil && strings.Contains(string(data), needle) {
				found = append(found, entry)
			}
		}
	}
	return found
}

// remoteTreeHolds returns the files under roots that contain needle.
func remoteTreeHolds(needle string, roots ...string) []string {
	var found []string
	for _, root := range roots {
		_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
			if err != nil || !info.Mode().IsRegular() {
				return nil
			}
			if data, err := os.ReadFile(path); err == nil && strings.Contains(string(data), needle) {
				found = append(found, path)
			}
			return nil
		})
	}
	return found
}

// TestRemoteRunCompletesWithoutSendingTheKey runs a whole turn on the
// sandbox. While the stand-in holds the turn open, no process or run folder
// on this server holds the key; afterwards, nothing on the machine does
// either, the sandbox's own placeholder survived, and the project's secrets,
// the backend-issued variables, the user home, and the workspace arrived.
func TestRemoteRunCompletesWithoutSendingTheKey(t *testing.T) {
	rp := remoteNewProvider(t, false, true)
	rp.server.host.SendSecrets = true
	rp.projects.secrets = []service.ProjectSecret{{Key: "PROJECT_SECRET", Value: "project-secret-value"}}
	runsBefore := remoteRunDirs()
	foldersBefore := remoteFolders()
	ctx, cancel := context.WithTimeout(rp.ctx(), 2*time.Minute)
	defer cancel()
	var events []service.Event
	var mu sync.Mutex
	done := make(chan error, 1)
	go func() {
		done <- rp.provider.Run(ctx, rp.request("gate", ""), func(event service.Event) {
			mu.Lock()
			events = append(events, event)
			mu.Unlock()
		})
	}()
	if !remoteWaitFor(60*time.Second, rp.started) {
		t.Fatalf("the stand-in never started; Run returned %v", func() error {
			select {
			case err := <-done:
				return err
			default:
				return nil
			}
		}())
	}
	for _, needle := range []string{remoteAPIKey, remoteGatewayUser} {
		if found := remoteLocalProblems(needle); len(found) > 0 {
			t.Fatalf("%q is on this server while the turn runs: %v", needle, found)
		}
	}
	var runDirs []string
	for dir := range remoteRunDirs() {
		runDirs = append(runDirs, dir)
	}
	if found := remoteTreeHolds(remoteAPIKey, runDirs...); len(found) > 0 {
		t.Fatalf("the key is in a run folder: %v", found)
	}
	if err := os.WriteFile(filepath.Join(rp.rec, "go"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run() = %v", err)
		}
	case <-time.After(time.Minute):
		t.Fatal("Run never returned")
	}
	mu.Lock()
	completed := false
	for _, event := range events {
		completed = completed || event.Type == service.EventRunCompleted
	}
	mu.Unlock()
	if !completed {
		t.Fatalf("no completion event among %d events", len(events))
	}

	env, err := os.ReadFile(filepath.Join(rp.rec, "env"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"ANTHROPIC_AUTH_TOKEN=" + remotePlaceholder, "PROJECT_SECRET=project-secret-value",
		"REMOTE_APPLICATION_GRANT=short-lived-grant", "HOME=" + rp.server.host.UserHome, "ANTHROPIC_BASE_URL=",
	} {
		if !strings.Contains(string(env), want) {
			t.Errorf("the sandbox's environment lacks %q", want)
		}
	}
	if pwd, _ := os.ReadFile(filepath.Join(rp.rec, "pwd")); strings.TrimSpace(string(pwd)) != rp.server.host.Workspace {
		t.Errorf("the command ran in %q, want %q", pwd, rp.server.host.Workspace)
	}
	if stdin, _ := os.ReadFile(filepath.Join(rp.rec, "stdin")); !strings.Contains(string(stdin), "hello there") {
		t.Errorf("the prompt did not arrive: %q", stdin)
	}
	for _, needle := range []string{remoteAPIKey, remoteGatewayUser} {
		if found := remoteTreeHolds(needle, rp.rec, rp.server.host.UserHome, rp.server.host.Workspace); len(found) > 0 {
			t.Errorf("%q is in files on the machine: %v", needle, found)
		}
	}
	if rp.projects.started.Load() != 0 || rp.ports.calls.Load() != 0 {
		t.Errorf("the project container was used: started %d, ports %d", rp.projects.started.Load(), rp.ports.calls.Load())
	}
	if _, err := os.Stat(filepath.Join(rp.lxc, "args")); err == nil {
		t.Error("a container command ran")
	}
	if !remoteWaitFor(10*time.Second, func() bool { return len(remoteNewRunDirs(runsBefore)) == 0 }) {
		t.Errorf("run folders are left on this server: %v", remoteNewRunDirs(runsBefore))
	}
	if !remoteWaitFor(remoteCleanup, func() bool { return len(remoteNewFolders(foldersBefore)) == 0 }) {
		t.Errorf("folders are left on the machine: %v", remoteNewFolders(foldersBefore))
	}
}

// TestRemoteRunFailureAndCancelLeaveNothing checks that a turn that fails
// and a turn that is cancelled mid-way both remove the local run folder, and
// that the cancel stops the whole remote process tree.
func TestRemoteRunFailureAndCancelLeaveNothing(t *testing.T) {
	rp := remoteNewProvider(t, false, true)
	runsBefore := remoteRunDirs()
	foldersBefore := remoteFolders()
	err := rp.provider.Run(rp.ctx(), rp.request("fail", ""), func(service.Event) {})
	if err == nil {
		t.Fatal("a failing turn reported success")
	}
	for _, secret := range []string{remoteAPIKey, remoteGatewayUser} {
		if strings.Contains(err.Error(), secret) {
			t.Fatalf("the error shows a secret: %v", err)
		}
	}
	if !remoteWaitFor(10*time.Second, func() bool { return len(remoteNewRunDirs(runsBefore)) == 0 }) {
		t.Fatalf("a failed run left folders: %v", remoteNewRunDirs(runsBefore))
	}

	if err := os.Remove(filepath.Join(rp.rec, "started")); err != nil {
		t.Fatal(err)
	}
	mark := strconv.Itoa(4000000 + rand.Intn(5000000))
	ctx, cancel := context.WithCancel(rp.ctx())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- rp.provider.Run(ctx, rp.request("hold", mark), func(service.Event) {}) }()
	if !remoteWaitFor(60*time.Second, func() bool { return rp.started() && len(remoteProcessesWith(mark)) > 0 }) {
		t.Fatal("the stand-in never held the turn open")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Minute):
		t.Fatal("Run kept going after its context ended")
	}
	remoteExpectGone(t, mark, foldersBefore)
	if !remoteWaitFor(10*time.Second, func() bool { return len(remoteNewRunDirs(runsBefore)) == 0 }) {
		t.Fatalf("a cancelled run left folders: %v", remoteNewRunDirs(runsBefore))
	}
}

// TestRemoteRunRefusals checks what a remote run refuses: a subscription
// login, a harness whose launch places assets, and a resolver that fails.
// Each fails before the machine runs anything, and the last also before the
// project container, a container command, or the host is touched.
func TestRemoteRunRefusals(t *testing.T) {
	t.Run("subscription login", func(t *testing.T) {
		rp := remoteNewProvider(t, false, true)
		project := service.Project{ID: "abcd", ContainerName: "c", Status: service.ProjectStatusRunning}
		native := claudeNewTestRuntime(module.BuildDependencies{
			Projects: claudeFakeClaudeProjects{project: project}, Containers: claudeContainerDependencies(), RemoteHosts: rp.resolver,
		}).Lookup(service.ProviderClaude)
		err := native.Run(context.Background(), service.RunRequest{ProjectID: "abcd", ConversationID: "chat", Prompt: "hi"}, func(service.Event) {})
		if !errors.Is(err, runner.ErrRemoteNeedsAPIKey) {
			t.Fatalf("Run() = %v, want ErrRemoteNeedsAPIKey", err)
		}
		if rp.server.proxy.accepted.Load() != 0 || rp.started() {
			t.Fatal("a subscription run reached the machine")
		}
	})
	t.Run("assets outside the home", func(t *testing.T) {
		// A launch asset must lie below /root or /workspace to pass the
		// manifest, so the machine's home is set to decide the outcome. The
		// test user cannot write below /root, so the control only shows that
		// an asset inside the home is attempted, not refused.
		for _, tc := range []struct {
			name string
			home func(t *testing.T) string
			path string
			ok   bool
		}{
			{"outside", remoteMkdir, "/root/.acme/rules.md", false},
			{"workspace", remoteMkdir, "/workspace/.acme/rules.md", false},
			{"a sibling that shares the prefix", func(*testing.T) string { return "/root/other" }, "/root/other2/rules.md", false},
			{"inside (control)", func(*testing.T) string { return "/root" }, "/root/.acme/rules.md", true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				home, path := tc.home(t), tc.path
				server := remoteStartGateway(t)
				server.host.UserHome = home
				resolver := &remoteResolver{host: &server.host}
				accounts := &memoryAccounts{sets: map[service.ProviderID]auth.AccountSet{}}
				policy := runnerAccountsPolicy()
				factory, err := runner.NewFactory(remoteAssetAdapter{path: path}, service.HostEnvironment{Home: t.TempDir(), Environ: os.Environ})
				if err != nil {
					t.Fatal(err)
				}
				catalog, err := module.NewCatalog(factory)
				if err != nil {
					t.Fatal(err)
				}
				runtime, err := catalog.Build(module.BuildDependencies{
					Projects: &remoteProjects{}, APIKeys: &authAPIKeyTestStore{keys: map[service.ProviderID]string{}},
					Accounts: auth.NewAccountVault(accounts, policy), AccountAuthorizer: runnerPolicy{allow: true}, CredentialSyncTimeout: time.Second,
					RemoteHosts: resolver,
				})
				if err != nil {
					t.Fatal(err)
				}
				ctx := rbac.ContextWithActor(context.Background(), rbac.UserActor("ana@example.com"))
				binding, _ := runtime.AuthBinding("acme")
				if err := binding.SetAPIKeyAccount(ctx, "First", "", "ak-40"); err != nil {
					t.Fatal(err)
				}
				err = runtime.Lookup("acme").Run(ctx, service.RunRequest{Provider: "acme", ProjectID: "project", ConversationID: "chat", Prompt: "hi"}, func(service.Event) {})
				if tc.ok {
					if err == nil || err.Error() == runner.ErrRemoteAssets.Error() {
						t.Fatalf("Run() = %v, want an attempt that failed on the machine", err)
					}
					return
				}
				if err == nil || err.Error() != runner.ErrRemoteAssets.Error() {
					t.Fatalf("Run() = %v, want a plain ErrRemoteAssets refusal", err)
				}
				if entries, _ := os.ReadDir(home); len(entries) != 0 {
					t.Fatalf("the machine's home was written to: %d entries", len(entries))
				}
				if _, err := os.Stat(path); err == nil {
					t.Fatalf("%s was written", path)
				}
			})
		}
	})
	t.Run("resolver fails", func(t *testing.T) {
		rp := remoteNewProvider(t, false, true)
		lost := errors.New("the sandbox is gone")
		rp.resolver.err = lost
		err := rp.provider.Run(rp.ctx(), rp.request("", ""), func(service.Event) {})
		if !errors.Is(err, lost) {
			t.Fatalf("Run() = %v, want the resolver's error", err)
		}
		if rp.started() || rp.server.proxy.accepted.Load() != 0 {
			t.Fatal("the machine was used")
		}
		if rp.projects.started.Load() != 0 || rp.ports.calls.Load() != 0 {
			t.Fatalf("the project container was used: started %d, ports %d", rp.projects.started.Load(), rp.ports.calls.Load())
		}
		if _, err := os.Stat(filepath.Join(rp.lxc, "args")); err == nil {
			t.Fatal("a container command ran")
		}
	})
	t.Run("no resolver keeps the container", func(t *testing.T) {
		rp := remoteNewProvider(t, false, false)
		if err := rp.provider.Run(rp.ctx(), rp.request("", ""), func(service.Event) {}); err != nil {
			t.Fatalf("Run() = %v", err)
		}
		if rp.resolver.calls.Load() != 0 || rp.started() || rp.server.proxy.accepted.Load() != 0 {
			t.Fatal("the machine was used without a resolver")
		}
		if rp.projects.started.Load() == 0 || rp.ports.calls.Load() == 0 {
			t.Fatal("the project container was not prepared")
		}
		if _, err := os.Stat(filepath.Join(rp.lxc, "args")); err != nil {
			t.Fatal("no container command ran")
		}
	})
	t.Run("resolver names no machine", func(t *testing.T) {
		rp := remoteNewProvider(t, false, true)
		rp.resolver.host = nil
		if err := rp.provider.Run(rp.ctx(), rp.request("", ""), func(service.Event) {}); err != nil {
			t.Fatalf("Run() = %v", err)
		}
		if rp.resolver.calls.Load() != 1 || rp.started() || rp.projects.started.Load() == 0 {
			t.Fatal("a run the resolver left to the container did not use the container")
		}
	})
}

// TestRemoteCodexRunPlacesItsCatalogAndNothingElse runs a whole withcodex
// turn on the sandbox: the vendor's model catalog is written under the
// sandbox user's home, at the path the app server's arguments name, with its
// mode; the key reaches nothing on the machine; and no container is used.
func TestRemoteCodexRunPlacesItsCatalogAndNothingElse(t *testing.T) {
	rp := remoteNewProvider(t, true, true)
	runsBefore := remoteRunDirs()
	var completed bool
	err := rp.provider.Run(rp.ctx(), rp.request("", ""), func(event service.Event) {
		completed = completed || event.Type == service.EventRunCompleted
	})
	if err != nil || !completed {
		t.Fatalf("Run() = %v, completed %v", err, completed)
	}
	data, err := os.ReadFile(filepath.Join(rp.rec, "args"))
	if err != nil {
		t.Fatal(err)
	}
	var catalog string
	for _, arg := range strings.Split(strings.TrimSuffix(string(data), "\x00"), "\x00") {
		if rest, ok := strings.CutPrefix(arg, `model_catalog_json="`); ok {
			catalog = strings.TrimSuffix(rest, `"`)
		}
	}
	home := rp.server.host.UserHome
	if !strings.HasPrefix(catalog, home+"/") || strings.Contains(catalog, "/root/") {
		t.Fatalf("the catalog path %q is not under the user home %q", catalog, home)
	}
	info, err := os.Stat(catalog)
	if err != nil || info.Mode().Perm() != 0o644 {
		t.Fatalf("the catalog is %v, %v", info, err)
	}
	content, _ := os.ReadFile(catalog)
	var parsed struct {
		Models []json.RawMessage `json:"models"`
	}
	if json.Unmarshal(content, &parsed) != nil || len(parsed.Models) == 0 {
		t.Fatalf("the catalog is not a model catalog: %.80s", content)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(catalog), ".asset-*")); len(left) > 0 {
		t.Fatalf("temporary files are left: %v", left)
	}
	if found := remoteTreeHolds(remoteAPIKey, rp.rec, home, rp.server.host.Workspace); len(found) > 0 {
		t.Fatalf("the key is in files on the machine: %v", found)
	}
	if rp.projects.started.Load() != 0 || rp.ports.calls.Load() != 0 {
		t.Fatal("the project container was used")
	}
	if _, err := os.Stat(filepath.Join(rp.lxc, "args")); err == nil {
		t.Fatal("a container command ran")
	}
	if !remoteWaitFor(10*time.Second, func() bool { return len(remoteNewRunDirs(runsBefore)) == 0 }) {
		t.Fatalf("run folders are left: %v", remoteNewRunDirs(runsBefore))
	}
}
