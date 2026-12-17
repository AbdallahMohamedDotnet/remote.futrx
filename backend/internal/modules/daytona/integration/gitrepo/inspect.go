// Package gitrepo reads an untrusted checkout without contacting its remote.
package gitrepo

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
)

// checkout runs Git with private metadata and a shared inspection deadline.
type checkout struct {
	ctx           context.Context
	dir, metadata string
}

// Inspect reads the workspace at directory using production origin rules.
func Inspect(ctx context.Context, directory string) (daytona.Repository, error) {
	return inspect(ctx, directory, false)
}

// InspectForTest also permits a loopback HTTP(S) fixture.
func InspectForTest(ctx context.Context, directory string) (daytona.Repository, error) {
	return inspect(ctx, directory, true)
}

// inspect returns only fixed problem messages, never Git diagnostics.
func inspect(parent context.Context, directory string, loopback bool) (daytona.Repository, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	var repo daytona.Repository
	problem := func(message string) (daytona.Repository, error) {
		repo.Problem = message
		return repo, ctx.Err()
	}
	dir, err := filepath.Abs(directory)
	if err != nil || directory == "" {
		return problem("Choose a Git workspace.")
	}
	source := filepath.Join(dir, ".git")
	for _, path := range []string{dir, source, filepath.Join(source, "refs"), filepath.Join(source, "objects")} {
		info, err := os.Lstat(path)
		if err != nil || !info.IsDir() {
			return problem("Choose a workspace with its own Git repository.")
		}
	}
	metadata, err := os.MkdirTemp("", "git-inspection-*")
	if err != nil {
		return problem("Could not inspect the repository.")
	}
	defer os.RemoveAll(metadata)
	g := checkout{ctx, dir, metadata}

	// Only project data is shared. In particular, no config, commondir,
	// hooks or config.worktree can supply commands to status or object reads.
	// Git treats a symlink HEAD as a symbolic ref. Snapshot the actual
	// contents so all commands inspect the same HEAD representation.
	headPath := filepath.Join(source, "HEAD")
	if info, err := os.Lstat(headPath); err != nil || !info.Mode().IsRegular() || info.Size() > 4096 {
		return problem("The Git HEAD is missing or invalid.")
	}
	file, err := os.OpenFile(headPath, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return problem("Could not read the Git HEAD.")
	}
	head, err := io.ReadAll(io.LimitReader(file, 4097))
	file.Close()
	if err != nil || len(head) > 4096 || os.WriteFile(filepath.Join(metadata, "HEAD"), head, 0600) != nil {
		return problem("Could not read the Git HEAD.")
	}
	for _, name := range []string{"refs", "objects", "packed-refs", "index", "shallow"} {
		from := filepath.Join(source, name)
		if info, err := os.Lstat(from); os.IsNotExist(err) {
			continue
		} else if err != nil || info.Mode()&os.ModeSymlink != 0 || (!info.IsDir() && !info.Mode().IsRegular()) {
			return problem("The Git metadata is invalid.")
		}
		if os.Symlink(from, filepath.Join(metadata, name)) != nil {
			return problem("Could not inspect the repository.")
		}
	}
	config := filepath.Join(source, "config")
	if info, err := os.Lstat(config); err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return problem("The Git configuration is missing or invalid.")
	}
	// --file reads exactly the local file, without loading it as Git's
	// runtime configuration, even during repository discovery.
	get := func(key string) (string, int) {
		return g.run("config", "--file", config, "--no-includes", "--get", key)
	}
	if format, _ := get("extensions.objectformat"); strings.EqualFold(format, "sha256") {
		if os.WriteFile(filepath.Join(metadata, "config"), []byte("[core]\nrepositoryformatversion = 1\n[extensions]\nobjectformat = sha256\n"), 0600) != nil {
			return problem("Could not inspect the repository.")
		}
	}
	raw, code := get("remote.origin.url")
	if code != 0 || len(raw) > 2048 {
		return problem("Set an HTTPS origin for this repository.")
	}
	repo.Origin = daytona.RepositoryOrigin(raw, loopback)
	if repo.Origin == "" {
		return problem("Use an HTTPS origin with a valid repository address.")
	}
	ref, code := g.run("symbolic-ref", "-q", "HEAD")
	if code == 0 {
		branch, ok := strings.CutPrefix(ref, "refs/heads/")
		if !ok || !daytona.ValidRepositoryBranch(branch) {
			return problem("Choose a supported Git branch.")
		}
		repo.Branch = branch
	} else if code != 1 {
		return problem("Could not read the Git branch.")
	}
	commit, code := g.run("rev-parse", "--verify", "HEAD^{commit}")
	if code != 0 || !daytona.ValidRepositoryCommit(commit) {
		return problem("Create a commit before starting a Daytona chat.")
	}
	repo.Commit = commit
	refs, code := g.run("for-each-ref", "--count=1", "--format=found", "--contains="+commit, "refs/remotes/origin/")
	if code != 0 {
		return problem("Could not check the origin tracking branches.")
	}
	repo.Unpushed = refs == ""
	status, code := g.run("status", "--porcelain=v1", "--ignore-submodules=all", "--untracked-files=normal")
	if code != 0 {
		return problem("Could not check for local changes.")
	}
	repo.Dirty = status != ""
	if repo.Unpushed {
		return problem("Push this commit to origin before starting a Daytona chat.")
	}
	return repo, ctx.Err()
}

// run bounds stdout and discards stderr because either may contain credentials.
func (g checkout) run(args ...string) (string, int) {
	flags := []string{"-c", "core.fsmonitor=false", "-c", "core.hooksPath=/dev/null", "-c", "core.untrackedCache=false", "-c", "safe.directory=" + g.dir}
	cmd := exec.CommandContext(g.ctx, "/usr/bin/git", append(flags, args...)...)
	cmd.Dir = g.metadata
	cmd.Env = []string{
		"PATH=/usr/bin:/bin", "GIT_DIR=" + g.metadata, "GIT_WORK_TREE=" + g.dir,
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0",
		"GIT_ALLOW_PROTOCOL=", "GIT_NO_LAZY_FETCH=1", "GIT_NO_REPLACE_OBJECTS=1",
	}
	pipe, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return "", -1
	}
	buf, err := io.ReadAll(io.LimitReader(pipe, 65537))
	// Any porcelain record proves the tree is dirty, even for a diff
	// larger than the capture limit. Drain the rest without retaining paths.
	if err == nil && len(buf) > 65536 && args[0] == "status" {
		_, err = io.Copy(io.Discard, pipe)
		buf = buf[:1]
	}
	pipe.Close()
	waitErr := cmd.Wait()
	if err != nil || len(buf) > 65536 {
		return "", -1
	}
	if waitErr != nil {
		return "", cmd.ProcessState.ExitCode()
	}
	return strings.TrimSuffix(string(buf), "\n"), 0
}
