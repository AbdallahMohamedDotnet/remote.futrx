package codex

import (
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

// NewCLISpec returns the shared Codex CLI installation policy used by
// providers backed by the Codex app-server protocol.
func NewCLISpec(name, imageLabel string) provisioning.CLISpec {
	return provisioning.CLISpec{
		Name:               name,
		ImageLabel:         imageLabel,
		Binary:             CodexHarnessBinary,
		VersionArgs:        []string{CodexHarnessVersionFlag},
		PackageName:        CodexHarnessPackage,
		Version:            provisioning.MustCLIVersion(CodexHarnessVersionPin),
		CheckVersion:       true,
		VerifyAfterInstall: true,
		ReportVersion:      true,
		InstallMode:        provisioning.InstallWithNPM,
		InstallTimeout:     CodexHarnessInstallTimeout,
		WaitTimeout:        CodexHarnessWaitTimeout,
	}
}

// remoteConfig returns the Codex -c overrides of a run with sign-in method
// method: for a run on a remote machine (adapter.MethodRemoteKey), a model
// provider named remote_openai that reads the key from the machine's
// OPENAI_API_KEY, selected as the model provider; none for any other run.
func remoteConfig(method string) []string {
	if method != adapter.MethodRemoteKey {
		return nil
	}
	return []string{
		"-c", `model_provider="` + remoteProvider + `"`,
		"-c", `model_providers.` + remoteProvider + `.name="` + remoteProviderName + `"`,
		"-c", `model_providers.` + remoteProvider + `.base_url="` + remoteBaseURL + `"`,
		"-c", `model_providers.` + remoteProvider + `.env_key="` + apiKeyVariable + `"`,
		"-c", `model_providers.` + remoteProvider + `.wire_api="` + remoteWireAPI + `"`,
	}
}

// AppServerArgs builds the shared app-server
// arguments around provider-specific Codex configuration arguments.
func AppServerArgs(providerConfig []string, req service.RunRequest) []string {
	args := make([]string, 1, 1+len(providerConfig)+4)
	args[0] = CodexHarnessAppServer
	args = append(args, providerConfig...)
	// Set process-wide policy at launch, before app-server initializes its tools.
	if req.ContextOperation == service.CompactContext {
		provider := compactModelProvider(req)
		if provider == localOpenAIProvider {
			args = append(args,
				"-c", `model_providers.openai_local_compact.name="OpenAI"`,
				"-c", `model_providers.openai_local_compact.wire_api="responses"`,
				"-c", "model_providers.openai_local_compact.requires_openai_auth=true",
			)
		}
		args = append(args, "-c", "model_providers."+provider+`.capabilities.remote_compaction="unsupported"`, "-c", "features.token_budget=false")
		return append(args,
			"-c", "mcp_servers={}",
			"-c", "features.shell_tool=false",
			"-c", "features.unified_exec=false",
			"-c", "features.apps=false",
			"-c", "features.hooks=false",
			"-c", "features.multi_agent=false",
			"-c", `web_search="disabled"`,
		)
	}
	// Repeated fit probes must not run project compaction hooks. Keep the
	// receiver's normal model, tool declarations and native compact provider.
	if req.ContextOperation == service.CompactIncomingContext {
		args = append(args, "-c", "features.hooks=false")
	}
	return args
}

// compactModelProvider returns the model provider a compaction fork of req
// uses: a run on a remote machine uses the remote provider, which needs no
// ChatGPT login; Codex's own runs use the local OpenAI provider that
// AppServerArgs configures for compaction, and a harness that runs Codex
// against another vendor, such as MiniMax, keeps its own, which it names
// after its ID.
func compactModelProvider(req service.RunRequest) string {
	if req.Remote {
		return remoteProvider
	}
	id := req.Provider
	if id == "" || id == service.ProviderCodex {
		return localOpenAIProvider
	}
	return string(id)
}
