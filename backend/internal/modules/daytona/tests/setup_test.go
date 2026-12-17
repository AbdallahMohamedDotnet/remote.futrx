package tests

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona/integration/daytonaapi"
)

func TestPrepareAgent(t *testing.T) {
	home := t.TempDir()
	git := func(args ...string) string {
		cmd := exec.Command("git", args...)
		cmd.Dir = home
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-b", "main", "origin")
	commit := func() string {
		git("-C", "origin", "-c", "user.name=test", "-c", "user.email=test@example.invalid", "commit", "--allow-empty", "-m", "test")
		return git("-C", "origin", "rev-parse", "HEAD")
	}
	base := commit()
	commit()
	if err := os.WriteFile(filepath.Join(home, "npm"), []byte(`#!/bin/sh
set -eu
test -z "${ANTHROPIC_API_KEY:-}${OPENAI_API_KEY:-}${CODEX_API_KEY:-}"
mkdir -p "$HOME/.local/bin"
case "$*" in
 *"@openai/codex@1.2.3") echo 'echo codex-cli 1.2.3' > "$HOME/.local/bin/codex";;
 *"@anthropic-ai/claude-code@1.2.3") echo 'echo "1.2.3 (Claude Code)"' > "$HOME/.local/bin/claude";;
 *) exit 1;;
esac
chmod +x "$HOME"/.local/bin/*
`), 0700); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/sandboxes/") && r.Header.Get("Authorization") != "Bearer fake-project" {
			t.Error("control plane did not receive the project credential")
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		mux.ServeHTTP(w, r)
	}))
	defer server.Close()
	mux.HandleFunc("GET /sandboxes/box", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		proxy := server.URL + "/toolbox"
		if _, err := os.Stat(filepath.Join(home, "enabled")); err == nil {
			proxy = server.URL
		}
		fmt.Fprintf(w, `{"id":"box","name":"box","class":"linux","status":"running","cpu":1,"cores_max":2,"memory_mib":1024,"disk_mib":2048,"region_id":"region-a","port_map":[],"labels":{},"ssh_gateway_host":"regional.example","ssh_gateway_port":2223,"toolbox_proxy_url":"%s"}`, proxy)
	})
	mux.HandleFunc("POST /sandboxes/box/reset-idle-timer", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"id":"box","lifecycle_policy":{"wake_on_request":false}}`)
	})
	mux.HandleFunc("POST /sandboxes/box/access-token", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var v struct {
			Operations []string
			Ports      []int
			TTL        int `json:"ttl_seconds"`
		}
		if json.NewDecoder(r.Body).Decode(&v) != nil || len(v.Operations) != 1 || v.Ports == nil || len(v.Ports) != 0 || v.TTL != 900 {
			t.Error("unexpected grant")
			w.WriteHeader(400)
			return
		}
		op := v.Operations[0]
		if op != "toolbox:exec" && op != "ssh" {
			t.Error("unexpected operation")
		}
		if override, err := os.ReadFile(filepath.Join(home, op)); err == nil {
			w.Write(override)
			return
		}
		fmt.Fprintf(w, `{"access_token":"fake-%s","token_type":"Bearer","expires_at":"2099-01-01T00:00:00Z","operations":[%q],"ports":[]}`, op, op)
	})
	process := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var v struct{ Argv []string }
		if r.Header.Get("Authorization") != "Bearer fake-toolbox:exec" || json.NewDecoder(r.Body).Decode(&v) != nil || len(v.Argv) != 9 || v.Argv[4] != "https://example.invalid/repo" {
			t.Error("unsafe toolbox request")
			w.WriteHeader(400)
			return
		}
		// Substitute only the fixture repository and protocol inside the fake.
		v.Argv[2] = strings.ReplaceAll(v.Argv[2], "GIT_ALLOW_PROTOCOL=https", "GIT_ALLOW_PROTOCOL=file")
		v.Argv[4] = filepath.Join(home, "origin")
		cmd := exec.CommandContext(r.Context(), v.Argv[0], v.Argv[1:]...)
		cmd.Dir = home
		cmd.Env = []string{"HOME=" + home, "PATH=" + home + ":/usr/bin:/bin", "OPENAI_API_KEY=placeholder"}
		if _, err := os.Stat(filepath.Join(home, "enabled")); err == nil {
			cmd.Env = append(cmd.Env, "ANTHROPIC_API_KEY=placeholder")
		}
		out, _ := cmd.Output()
		if strings.Contains(string(out), "placeholder") {
			t.Error("printed placeholder")
		}
		data, _ := json.Marshal(string(out))
		fmt.Fprintf(w, `{"id":"p","kind":"exec","state":"terminal","reason":"exited","exitCode":%d,"cwd":"/","createdAt":"2026-01-01T00:00:00Z","stdin":"closed","keepLogs":"on_exit_ttl","truncatedHead":false,"logs":{"frames":[{"cursor":"1","channel":"stdout","data":%s,"timestamp":1}],"nextCursor":"1","eof":true,"truncatedHead":false}}`, cmd.ProcessState.ExitCode(), data)
	}
	mux.HandleFunc("POST /toolbox/box/processes", process)
	mux.HandleFunc("POST /box/processes", process)
	client := daytonaapi.New()
	conn := daytona.Connection{APIURL: server.URL, APIKey: "fake-project"}
	var steps []string
	spec := daytona.AgentSetup{Origin: "https://user:private@example.invalid/repo?private", Branch: "main", Commit: base, Provider: "codex", Version: "1.2.3", Progress: func(step string) { steps = append(steps, step) }}
	run := func() (daytona.AgentTarget, error) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		return client.PrepareAgent(ctx, conn, "box", spec)
	}
	target, err := run()
	if err != nil {
		t.Fatal(err)
	}
	if target.Host != "regional.example" || target.Port != 2223 || target.User.Reveal() != "box#fake-ssh" || target.Home != home || !slices.Equal(steps, []string{"cloning", "installing"}) || git("-C", target.Workspace, "rev-parse", "HEAD") != base {
		t.Fatal("wrong target, progress or checkout")
	}
	git("-C", target.Workspace, "checkout", "origin/main")
	steps = nil
	if _, err = run(); err != nil || len(steps) != 0 || git("-C", target.Workspace, "rev-parse", "HEAD") == base {
		t.Fatalf("resume changed workspace: %v", err)
	}
	spec.Provider = "claude"
	if _, err = run(); err == nil || !strings.Contains(err.Error(), "model key") {
		t.Fatalf("missing placeholder: %v", err)
	}
	if err = os.WriteFile(filepath.Join(home, "enabled"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = run(); err != nil || !slices.Equal(steps, []string{"installing"}) {
		t.Fatalf("install: %v", err)
	}
	for _, tc := range []struct{ name, operation, grant, ports string }{
		{"unrestricted ports", "toolbox:exec", `"toolbox:exec"`, "null"},
		{"preview grant", "ssh", `"ssh"`, "[8080]"},
		{"extra operation", "toolbox:exec", `"toolbox:exec","ssh"`, "[]"},
		{"wrong operation", "ssh", `"toolbox:exec"`, "[]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file := filepath.Join(home, tc.operation)
			reply := fmt.Sprintf(`{"access_token":"fake","token_type":"Bearer","expires_at":"2099-01-01T00:00:00Z","operations":[%s],"ports":%s}`, tc.grant, tc.ports)
			if err := os.WriteFile(file, []byte(reply), 0600); err != nil {
				t.Fatal(err)
			}
			defer os.Remove(file)
			if _, err := run(); !errors.Is(err, daytona.ErrRemoteRejected) {
				t.Fatalf("unexpected grant result: %v", err)
			}
		})
	}
	spec.Origin = "ssh://example.invalid/repo"
	if _, err = run(); err == nil {
		t.Fatal("accepted SSH origin")
	}
}
