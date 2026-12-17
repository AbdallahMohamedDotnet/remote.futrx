package tests

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona/integration/daytonaapi"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
)

type workspaceFixture struct {
	service.Remote
	service.WorkspaceTools
	opened int
}

func (f *workspaceFixture) WithWorkspace(_ context.Context, _ daytona.Connection, _, _ string, use func(service.WorkspaceTools) error) error {
	f.opened++
	return use(f)
}

func (f *workspaceFixture) Read(_ context.Context, name string) (string, error) {
	return name, nil
}

func TestWorkspaceChatAccess(t *testing.T) {
	f := &workspaceFixture{}
	e := newEnv(t, func(cfg *settings) {
		cfg.remote = func(r service.Remote) service.Remote { f.Remote = r; return f }
	})
	box := e.made(alice, "chat-tools")
	ctx := e.ctx(alice)
	if err := e.store.UpdateState(ctx, func(state *daytona.State) error {
		state.Records[0].ProjectID = projectA
		state.Records[0].ChatID = "chat"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	member := true
	e.svc.SetChatSources(service.ChatSources{
		Installed: func(context.Context, string) bool { return true },
		Admin:     e.people.IsAdmin,
		Member:    func(context.Context, project.ID, string) (bool, error) { return member, nil },
	})
	e.grantProject(alice, daytona.PermissionChatsRun, projectA)
	route := path(box.ID, "file") + "?path=/hello"
	e.call(alice, "GET", route, nil).want(t, 200)
	member = false
	e.call(alice, "GET", route, nil).want(t, 404)
	member = true
	e.denyProject(alice, daytona.PermissionChatsRun, projectA)
	e.call(alice, "GET", route, nil).want(t, 403)
	e.denyProject(manager, daytona.PermissionChatsRun, projectA)
	e.call(manager, "GET", route, nil).want(t, 403)
	if f.opened != 1 {
		t.Fatalf("opened workspace %d times", f.opened)
	}
}

func TestWorkspaceEditorBounds(t *testing.T) {
	box := service.Workspace{}
	for _, name := range []string{"", "/", "relative", "/a/../b", "/a//b", "/a\x00", "/\xff"} {
		if _, err := box.Read(t.Context(), name); !errors.Is(err, daytona.ErrInvalid) {
			t.Errorf("read %q: %v", name, err)
		}
	}
	for _, data := range []string{"\xff", "a\x00", strings.Repeat("x", daytona.WorkspaceFileBytes+1)} {
		if err := box.Write(t.Context(), "/file", data); !errors.Is(err, daytona.ErrInvalid) {
			t.Errorf("write %d bytes: %v", len(data), err)
		}
	}
}

// workspaceServer exercises the pinned SDK over HTTP, including its second
// sandbox lookup after the operation-specific grant is issued.
func workspaceServer(t *testing.T, operation, base string, toolbox http.Handler) daytona.Connection {
	t.Helper()
	mux := http.NewServeMux()
	var grants atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasPrefix(r.URL.Path, "/sandboxes/") {
			if r.Header.Get("Authorization") != "Bearer fixture-project" {
				t.Error("wrong project authorization")
				w.WriteHeader(401)
				return
			}
			mux.ServeHTTP(w, r)
			return
		}
		if operation == "" || grants.Load() == 0 || r.Header.Get("Authorization") != "Bearer delegated-"+operation {
			t.Error("toolbox request without the expected scoped token")
			w.WriteHeader(403)
			return
		}
		toolbox.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	mux.HandleFunc("GET /sandboxes/box", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"id":"box","name":"box","class":"linux","status":"running","cpu":1,"cores_max":2,"memory_mib":1024,"disk_mib":2048,"region_id":"region-a","port_map":[],"labels":{"futrx.instance":"local"},"toolbox_proxy_url":%q}`, server.URL+base)
	})
	mux.HandleFunc("POST /sandboxes/box/access-token", func(w http.ResponseWriter, r *http.Request) {
		var grant struct {
			Operations []string
			Ports      []int
			TTL        int `json:"ttl_seconds"`
		}
		if operation == "" || json.NewDecoder(r.Body).Decode(&grant) != nil || len(grant.Operations) != 1 ||
			grant.Operations[0] != operation || grant.Ports == nil || len(grant.Ports) != 0 || grant.TTL != 900 {
			t.Error("unexpected workspace access grant")
			w.WriteHeader(400)
			return
		}
		grants.Add(1)
		fmt.Fprintf(w, `{"access_token":%q,"token_type":"Bearer","expires_at":"2099-01-01T00:00:00Z","operations":[%q],"ports":[]}`, "delegated-"+operation, operation)
	})
	mux.HandleFunc("POST /sandboxes/box/ports/8080/signed-preview-urls", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Seconds int `json:"expires_in_seconds"`
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil || body.Seconds != 60 {
			t.Error("unexpected preview lifetime")
		}
		fmt.Fprint(w, `{"url":"https://signed.invalid","token":"signed","expires_at":"2099-01-01T00:00:00Z"}`)
	})
	return daytona.Connection{APIURL: server.URL, APIKey: "fixture-project"}
}

func TestWorkspaceDelegatedFiles(t *testing.T) {
	mux := http.NewServeMux()
	const name = "/dir/a +#&.txt"
	const content = "hello 世界\n"
	mux.HandleFunc("GET /region/toolbox/box/files", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("path") != "/dir" || r.URL.Query().Get("depth") != "1" {
			t.Error("wrong list path or depth")
		}
		fmt.Fprint(w, `{"items":[{"name":"a +#&.txt","path":"/dir/a +#&.txt","size":13,"isDir":false,"mode":"-rw-r--r--","permissions":"0644","owner":"user","group":"user","modifiedAt":"2026-01-01T00:00:00Z","modTime":"2026-01-01"}]}`)
	})
	mux.HandleFunc("GET /region/toolbox/box/files/download", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("path") {
		case name:
			fmt.Fprint(w, content)
		case "/large":
			fmt.Fprint(w, strings.Repeat("x", daytona.WorkspaceFileBytes+1))
		default:
			t.Error("wrong download path")
		}
	})
	var written atomic.Bool
	mux.HandleFunc("POST /region/toolbox/box/files/upload", func(w http.ResponseWriter, r *http.Request) {
		file, _, err := r.FormFile("file")
		if err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		defer file.Close()
		data, err := io.ReadAll(file)
		if err != nil || string(data) != content || r.URL.Query().Get("path") != name {
			t.Error("wrong upload path or contents")
		}
		written.Store(true)
		w.WriteHeader(204)
	})
	conn := workspaceServer(t, "toolbox:fs", "/region/toolbox", mux)
	client := daytonaapi.New()
	ctx := t.Context()
	read := func(tools service.WorkspaceTools) error {
		got, err := tools.Read(ctx, name)
		if err == nil && got != content {
			t.Errorf("unexpected data %q", got)
		}
		return err
	}
	if err := client.WithWorkspace(ctx, conn, "box", "other", read); !errors.Is(err, daytona.ErrForeign) {
		t.Fatalf("foreign instance: %v", err)
	}
	for _, id := range []string{"../box", "box/else", "box%2felse"} {
		if err := client.WithWorkspace(ctx, conn, id, "local", read); !errors.Is(err, daytona.ErrRemoteRejected) {
			t.Errorf("invalid id %q: %v", id, err)
		}
	}
	for operation, use := range map[string]func(service.WorkspaceTools) error{
		"read": read,
		"list": func(tools service.WorkspaceTools) error {
			got, err := tools.List(ctx, "/dir")
			if err == nil && (len(got) != 1 || got[0] != (service.FileEntry{Name: "a +#&.txt", Size: 13})) {
				t.Errorf("unexpected entries %+v", got)
			}
			return err
		},
		"write": func(tools service.WorkspaceTools) error {
			return tools.Write(ctx, name, content)
		},
		"oversize": func(tools service.WorkspaceTools) error {
			_, err := tools.Read(ctx, "/large")
			if !errors.Is(err, daytona.ErrInvalid) {
				t.Errorf("oversize read: %v", err)
			}
			return nil
		},
	} {
		if err := client.WithWorkspace(ctx, conn, "box", "local", use); err != nil {
			t.Errorf("%s: %v", operation, err)
		}
	}
	if !written.Load() {
		t.Error("upload never reached toolbox")
	}
}

func TestWorkspaceSignedPreview(t *testing.T) {
	conn := workspaceServer(t, "", "/toolbox", http.NotFoundHandler())
	err := daytonaapi.New().WithWorkspace(t.Context(), conn, "box", "local", func(tools service.WorkspaceTools) error {
		link, err := tools.Preview(t.Context(), 8080)
		if err == nil && (link.URL != "https://signed.invalid" || link.ExpiresAt != time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli()) {
			t.Error("incorrect signed preview")
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestWorkspaceDelegatedTerminal(t *testing.T) {
	mux := http.NewServeMux()
	var resized, killed, deleted atomic.Bool
	const process = `{"id":"p","kind":"pty","state":"running","cwd":"/home/daytona","stdin":"open","keepLogs":"until_cleanup","truncatedHead":false,"createdAt":"2026-01-02T03:04:05Z"}`
	mux.HandleFunc("POST /toolbox/box/processes", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Kind, Stdin string }
		if json.NewDecoder(r.Body).Decode(&body) != nil || body.Kind != "pty" || body.Stdin != "open" {
			t.Error("unexpected PTY create")
		}
		fmt.Fprint(w, process)
	})
	mux.HandleFunc("GET /toolbox/box/processes/p/logs", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"frames":[{"cursor":"a","channel":"pty","timestamp":1,"data":"JA=="}],"nextCursor":"next","truncatedHead":false,"eof":false}`)
	})
	mux.HandleFunc("GET /toolbox/box/processes/p/attach", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("cursor") != "next" {
			t.Error("missing replay cursor")
		}
		upgrader := websocket.Upgrader{}
		socket, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer socket.Close()
		_ = socket.SetReadDeadline(time.Now().Add(5 * time.Second))
		kind, data, err := socket.ReadMessage()
		if err != nil || kind != websocket.BinaryMessage || string(data) != "x\x00\xff" {
			t.Errorf("unexpected terminal input: %v", err)
			return
		}
		if err := socket.WriteMessage(websocket.BinaryMessage, data); err != nil {
			t.Error(err)
		}
	})
	mux.HandleFunc("POST /toolbox/box/processes/p/resize", func(w http.ResponseWriter, r *http.Request) {
		var size struct{ Cols, Rows int }
		resized.Store(json.NewDecoder(r.Body).Decode(&size) == nil && size.Cols == 101 && size.Rows == 37)
		w.WriteHeader(204)
	})
	mux.HandleFunc("GET /toolbox/box/processes/p", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, process)
	})
	mux.HandleFunc("POST /toolbox/box/processes/p/signals", func(w http.ResponseWriter, r *http.Request) {
		killed.Store(true)
		w.WriteHeader(204)
	})
	mux.HandleFunc("DELETE /toolbox/box/processes/p", func(w http.ResponseWriter, r *http.Request) {
		deleted.Store(killed.Load())
		w.WriteHeader(204)
	})
	conn := workspaceServer(t, "toolbox:exec", "/toolbox", mux)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	err := daytonaapi.New().WithWorkspace(ctx, conn, "box", "local", func(tools service.WorkspaceTools) error {
		return tools.Terminal(ctx, func(pty service.Terminal) error {
			if err := pty.Resize(ctx, 101, 37); err != nil {
				return err
			}
			if _, err := pty.Write([]byte("x\x00\xff")); err != nil {
				return err
			}
			buf := make([]byte, 4)
			if _, err := io.ReadFull(pty, buf); err != nil {
				return err
			}
			if string(buf) != "$x\x00\xff" {
				t.Error("lost terminal replay or live bytes")
			}
			cancel()
			return nil
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	if !resized.Load() || !deleted.Load() {
		t.Errorf("resized=%t killed=%t deleted=%t", resized.Load(), killed.Load(), deleted.Load())
	}
}

func TestWorkspaceRejectsMisdirectedToolbox(t *testing.T) {
	for _, base := range []string{
		"/proxy/{sandboxId}/files/other",
		"/proxy/{sandboxId}/files-extra",
		"/proxy/../toolbox",
		"/proxy%2Fbox",
	} {
		t.Run(base, func(t *testing.T) {
			conn := workspaceServer(t, "toolbox:fs", base, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				t.Error("delegated request reached an unexpected path")
				w.WriteHeader(403)
			}))
			err := daytonaapi.New().WithWorkspace(t.Context(), conn, "box", "local", func(tools service.WorkspaceTools) error {
				_, err := tools.Read(t.Context(), "/hello")
				return err
			})
			if err == nil {
				t.Error("accepted misdirected toolbox")
			}
		})
	}
}
