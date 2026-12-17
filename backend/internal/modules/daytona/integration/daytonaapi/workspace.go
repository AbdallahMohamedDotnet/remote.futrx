package daytonaapi

import (
	"context"
	"errors"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"

	sdk "go.daytona.com/sdk/v2"

	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
)

// setupArguments keeps repository data out of shell source and removes URL credentials.
func setupArguments(spec daytona.AgentSetup) ([]string, error) {
	origin, err := url.Parse(spec.Origin)
	if err != nil || origin.Scheme != "https" || origin.Hostname() == "" || origin.Path == "" || strings.ContainsAny(spec.Branch, "\x00\r\n") || !regexp.MustCompile(`^[a-fA-F0-9]{40}([a-fA-F0-9]{24})?$`).MatchString(spec.Commit) {
		return nil, errors.New("Daytona needs a public HTTPS repository and a full Git commit.")
	}
	origin.User = nil
	origin.RawQuery = ""
	origin.ForceQuery = false
	origin.Fragment = ""
	if (spec.Provider != "claude" && spec.Provider != "codex") || !regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`).MatchString(spec.Version) {
		return nil, errors.New("The Daytona agent or its pinned version is invalid.")
	}
	return []string{origin.String(), spec.Branch, strings.ToLower(spec.Commit), spec.Provider, spec.Version}, nil
}

// setupWorkspace probes first so a resumed turn emits no setup progress.
func setupWorkspace(ctx context.Context, sb *sdk.Sandbox, args []string, progress func(string)) (string, error) {
	probe, err := setupCommand(ctx, sb, args, `
test "$has_key" = yes || exit 42
printf '%s\n' "$HOME"
if test -e "$work" || test -L "$work"; then
 test ! -L "$work" && test -d "$work/.git" && test "$(cat "$work/.git/futrx-base")" = "$3" || exit 43
 printf 'existing\n'
else
 printf 'clone\n'
fi
if installed "$@"; then printf 'existing'; else printf 'install'; fi
`)
	if err != nil {
		return "", err
	}
	fields := strings.Split(probe, "\n")
	if len(fields) != 3 || !path.IsAbs(fields[0]) || path.Clean(fields[0]) != fields[0] || fields[0] == "/" || strings.ContainsAny(fields[0], "\r\x00") || (fields[1] != "existing" && fields[1] != "clone") || (fields[2] != "existing" && fields[2] != "install") {
		return "", errors.New("Daytona could not verify the agent home.")
	}
	if fields[1] == "clone" {
		if progress != nil {
			progress("cloning")
		}
		_, err = setupCommand(ctx, sb, args, `
tmp=$(mktemp -d "$HOME/.futrx-clone.XXXXXXXX")
trap 'rm -rf -- "$tmp"' EXIT
export GIT_ALLOW_PROTOCOL=https GIT_TERMINAL_PROMPT=0
git -c credential.helper= clone --no-checkout -- "$1" "$tmp"
git -C "$tmp" cat-file -e "$3^{commit}" || git -C "$tmp" -c credential.helper= fetch origin "$3"
if test -n "$2"; then
 git check-ref-format "refs/heads/$2"
 git -C "$tmp" checkout -B "$2" "$3" --
else
 git -C "$tmp" checkout --detach "$3" --
fi
test "$(git -C "$tmp" rev-parse HEAD)" = "$3"
printf '%s' "$3" > "$tmp/.git/futrx-base"
mv -Tn -- "$tmp" "$work"
test ! -d "$tmp"
`)
		if err != nil {
			return "", errors.New("Daytona could not clone the recorded commit. Check that it was pushed and the HTTPS repository is accessible without credentials.")
		}
	}
	if fields[2] == "install" {
		if progress != nil {
			progress("installing")
		}
		_, err = setupCommand(ctx, sb, args, `
case "$4" in
 claude) package=@anthropic-ai/claude-code ;;
 codex) package=@openai/codex ;;
esac
npm install --global --prefix "$HOME/.local" --no-audit --no-fund "$package@$5"
installed "$@"
`)
		if err != nil {
			return "", errors.New("Daytona could not install the pinned agent. Check npm and network access in the sandbox.")
		}
	}
	return fields[0], nil
}

// setupCommand suppresses diagnostics inside the sandbox and never propagates
// process output as an error. A server deadline also covers lost create replies.
func setupCommand(ctx context.Context, sb *sdk.Sandbox, args []string, script string) (string, error) {
	command := `set -eu
exec 2>/dev/null
has_key=no
case "$4" in
 claude) test -z "${ANTHROPIC_API_KEY:-}" || has_key=yes ;;
 codex) test -z "${CODEX_API_KEY:-}${OPENAI_API_KEY:-}" || has_key=yes ;;
esac
unset ANTHROPIC_API_KEY CODEX_API_KEY OPENAI_API_KEY
work="$HOME/futrx-workspace"
installed() {
 version=$("$HOME/.local/bin/$4" --version) || return 1
 case "$4:$version" in
 "claude:$5"|"claude:$5 (Claude Code)"|"codex:codex-cli $5") return 0 ;;
 *) return 1 ;;
 esac
}
` + script
	argv := append([]string{"/bin/sh", "-c", command, "setup"}, args...)
	result, err := sb.ExecArgs(ctx, argv, &sdk.ExecOptions{Timeout: 5 * time.Minute, ExecutionTimeout: 5 * time.Minute})
	if err != nil || result == nil || result.ExitCode == nil {
		if result != nil && result.ProcessID != "" {
			if h, e := sb.Process().Connect(result.ProcessID); e == nil {
				cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
				defer cancel()
				_ = h.Kill(cleanup, &sdk.KillProcessOptions{Signal: sdk.ProcessSignalKill})
			}
		}
		return "", errors.New("Daytona could not run the agent setup command.")
	}
	switch *result.ExitCode {
	case 0:
		return result.Stdout, nil
	case 42:
		return "", errors.New("The model key is unavailable in the Daytona sandbox.")
	case 43:
		return "", errors.New("Daytona could not verify the existing workspace. Its files were left untouched.")
	default:
		return "", errors.New("Daytona could not prepare the workspace.")
	}
}
