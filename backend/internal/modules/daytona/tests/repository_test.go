package tests

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona/integration/gitrepo"
)

func TestRepositoryOrigin(t *testing.T) {
	for raw, want := range map[string]string{
		"https://[git.example]/a":                     "",
		"https://user:dummy@host.example:443/o/r.git": "https://host.example:443/o/r.git",
		"https://host.example/a":                      "https://host.example/a",
		"http://host.example/a":                       "", "https://localhost/a": "", "https://127.0.0.1/a": "", "https://[::1]/a": "", "https://host.example:444/a": "",
		"git@host.example:a": "", "ssh://host.example/a": "", "git://host.example/a": "", "file:///a": "", "ext::a": "", "-https://host.example/a": "",
		"https://host.example/a b": "", "https://host.example/a\n": "", "https://host.example/a'": "", "https://host.example/a%0a": "", "https://host.example/a?x": "", "https://host.example/a#x": "", "https://host.example/" + strings.Repeat("a", 2048): "",
	} {
		if got := daytona.RepositoryOrigin(raw, false); got != want {
			t.Errorf("%q: got %q", raw, got)
		}
	}
	for _, branch := range []string{"-a", "a..b", "a.lock/b", "a/.b", "a;id", "a\nb", "a//b", "a.", "a$(id)"} {
		if daytona.ValidRepositoryBranch(branch) {
			t.Errorf("accepted %q", branch)
		}
	}
}

func TestRepositoryInspection(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		t.Run(format, func(t *testing.T) {
			dir := t.TempDir()
			git := func(args ...string) {
				cmd := exec.Command("git", args...)
				cmd.Dir = dir
				cmd.Env = []string{"PATH=/usr/bin:/bin", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("%v %s", err, out)
				}
			}
			write := func(path, data string) {
				if err := os.WriteFile(filepath.Join(dir, path), []byte(data), 0700); err != nil {
					t.Fatal(err)
				}
			}
			inspect := func() daytona.Repository {
				repo, err := gitrepo.Inspect(t.Context(), dir)
				if err != nil {
					t.Fatal(err)
				}
				return repo
			}
			git("init", "-b", "topic/one", "--object-format="+format)
			if inspect().Problem == "" {
				t.Fatal("accepted missing origin")
			}
			git("remote", "add", "origin", "https://user:dummy@git.example/o/r")
			if inspect().Problem == "" {
				t.Fatal("accepted unborn HEAD")
			}
			write("file", "original")
			write(".gitattributes", "file filter=trap\n")
			git("add", ".")
			git("-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "-m", "initial")
			if r := inspect(); !r.Unpushed || r.Problem == "" || r.Dirty {
				t.Fatalf("unpublished: %+v", r)
			}
			write("new", "new")
			if !inspect().Dirty {
				t.Fatal("missed untracked file")
			}
			git("add", "new")
			if !inspect().Dirty {
				t.Fatal("missed staged file")
			}
			git("-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "-m", "second")
			git("update-ref", "refs/remotes/origin/other", "HEAD")
			git("pack-refs", "--all")
			git("checkout", "--detach", "HEAD^")
			if r := inspect(); r.Branch != "" || r.Problem != "" || r.Unpushed || r.Dirty {
				t.Fatalf("detached: %+v", r)
			}
			git("checkout", "topic/one")
			canary := filepath.Join(dir, "ran")
			command := "touch " + canary
			write(".git/hooks/post-index-change", "#!/bin/sh\n"+command)
			write(".git/included", "[remote \"origin\"]\nurl = https://wrong.example/r\n[filter \"trap\"]\nclean = "+command+"\n")
			git("config", "core.fsmonitor", command)
			git("config", "filter.trap.clean", command)
			git("config", "url.https://wrong.example/.insteadOf", "https://")
			git("config", "include.path", "included")
			t.Setenv("GIT_DIR", "/invalid")
			write("file", "modified")
			r := inspect()
			if r.Problem != "" || !r.Dirty || r.Unpushed || r.Branch != "topic/one" || r.Origin != "https://git.example/o/r" || !daytona.ValidRepositoryCommit(r.Commit) {
				t.Fatalf("dirty: %+v", r)
			}
			if _, err := os.Stat(canary); !os.IsNotExist(err) {
				t.Fatal("workspace command executed")
			}
			git("config", "remote.origin.url", "http://127.0.0.1:1234/r")
			if inspect().Problem == "" {
				t.Fatal("production accepted loopback")
			}
			if r, err := gitrepo.InspectForTest(t.Context(), dir); err != nil || r.Problem != "" {
				t.Fatalf("fixture: %+v %v", r, err)
			}
			for _, link := range []bool{true, false} {
				outside := t.TempDir()
				path := filepath.Join(outside, ".git")
				if link {
					if err := os.Symlink(filepath.Join(dir, ".git"), path); err != nil {
						t.Fatal(err)
					}
				} else if err := os.WriteFile(path, []byte("gitdir: "+filepath.Join(dir, ".git")), 0600); err != nil {
					t.Fatal(err)
				}
				if r, err := gitrepo.InspectForTest(t.Context(), outside); err != nil || r.Problem == "" || r.Origin != "" {
					t.Fatal("accepted external git directory")
				}
			}
		})
	}
}
