package runtime

import (
	"context"
	"os/exec"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
)

// ContainerCommandSpec is the provider-owned portion of one lxc exec command.
// The builder preserves environment precedence while keeping provider CLI
// syntax in the adapter that understands it.
type ContainerCommandSpec struct {
	ContainerName      string
	WorkingDirectory   string
	PrefixEnvironment  []string
	Secrets            []service.ProjectSecret
	ExcludedSecrets    []string
	SuffixEnvironment  []string
	RuntimeEnvironment map[string]string
	Binary             string
	Arguments          []string
}

// BuildContainerCommand constructs, but does not start, an lxc exec command.
// Runtime keys mask same-named project secrets before invalid runtime names
// are discarded, preserving the backend-issued environment's precedence.
func BuildContainerCommand(ctx context.Context, spec ContainerCommandSpec) *exec.Cmd {
	workingDirectory := spec.WorkingDirectory
	if workingDirectory == "" {
		workingDirectory = service.ProjectWorkspacePath
	}
	args := []string{"exec", "--cwd", workingDirectory}
	for _, entry := range spec.Environment() {
		args = append(args, "--env", entry)
	}
	args = append(args, spec.ContainerName, "--", spec.Binary)
	args = append(args, spec.Arguments...)
	return exec.CommandContext(ctx, "lxc", args...)
}

// Environment returns the variables a command of spec starts with, in order
// of precedence from lowest to highest: the prefix, the project's secrets
// except the excluded ones and those the runtime environment sets, the
// suffix, and the runtime environment. A later entry of a name overrides an
// earlier one.
func (s ContainerCommandSpec) Environment() []string {
	entries := append([]string(nil), s.PrefixEnvironment...)
	excluded := make(map[string]struct{}, len(s.ExcludedSecrets))
	for _, key := range s.ExcludedSecrets {
		excluded[key] = struct{}{}
	}
	for _, secret := range s.Secrets {
		if _, skip := excluded[secret.Key]; skip {
			continue
		}
		if _, backendIssued := s.RuntimeEnvironment[secret.Key]; backendIssued {
			continue
		}
		entries = append(entries, secret.Key+"="+secret.Value)
	}
	entries = append(entries, s.SuffixEnvironment...)
	return append(entries, service.RuntimeEnvironment(s.RuntimeEnvironment)...)
}
