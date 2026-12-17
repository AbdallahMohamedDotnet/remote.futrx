package transport

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gorilla/websocket"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona/service"
)

// workspaceHandler handles one signed-in sandbox request.
type workspaceHandler func(http.ResponseWriter, *http.Request, service.Workspace)

// registerWorkspace binds the workspace routes to the signed-in caller.
func registerWorkspace(mux *http.ServeMux, sandbox string, svc *service.Service) {
	mount := func(method, suffix string, handle workspaceHandler) {
		mux.HandleFunc(method+" "+sandbox+suffix, func(w http.ResponseWriter, r *http.Request) {
			caller, ok := coretransport.RequireCaller(w, r)
			if !ok {
				return
			}
			handle(w, r, service.Workspace{Service: svc, Caller: caller, ID: r.PathValue(daytona.SandboxIDWildcard)})
		})
	}
	mount("GET", "/files", listFiles)
	mount("GET", "/file", readFile)
	mount("PUT", "/file", writeFile)
	mount("POST", "/ports", preview)
	mount("GET", "/terminal", terminal)
}

// listFiles returns the immediate children of path.
func listFiles(w http.ResponseWriter, r *http.Request, box service.Workspace) {
	entries, err := box.List(r.Context(), r.URL.Query().Get("path"))
	reply(w, http.StatusOK, map[string][]service.FileEntry{"entries": entries}, err)
}

// readFile returns text in a JSON envelope.
func readFile(w http.ResponseWriter, r *http.Request, box service.Workspace) {
	content, err := box.Read(r.Context(), r.URL.Query().Get("path"))
	reply(w, http.StatusOK, map[string]string{"content": content}, err)
}

// writeFile distinguishes an empty file from a missing value.
func writeFile(w http.ResponseWriter, r *http.Request, box service.Workspace) {
	var input struct {
		Content *string `json:"content"`
	}
	if !decodeBounded(w, r, &input, 6*daytona.WorkspaceFileBytes+daytona.MaxRequestBytes) {
		return
	}
	if input.Content == nil {
		sendError(w, daytona.ErrInvalid)
		return
	}
	noContent(w, box.Write(r.Context(), r.URL.Query().Get("path"), *input.Content))
}

// preview returns the signed URL directly to the authorized caller.
func preview(w http.ResponseWriter, r *http.Request, box service.Workspace) {
	var input struct {
		Port int `json:"port"`
	}
	if !decode(w, r, &input) {
		return
	}
	link, err := box.Preview(r.Context(), input.Port)
	reply(w, http.StatusOK, link, err)
}

// terminal validates browser origin before starting a process. Authorization
// and PTY creation finish before the HTTP connection changes protocols.
func terminal(w http.ResponseWriter, r *http.Request, box service.Workspace) {
	origin, err := url.Parse(r.Header.Get("Origin"))
	if err != nil || !strings.EqualFold(origin.Host, r.Host) || origin.User != nil || (origin.Scheme != "https" && origin.Scheme != "http") {
		sendError(w, daytona.ErrForbidden)
		return
	}
	if r.Method != http.MethodGet || !websocket.IsWebSocketUpgrade(r) {
		sendError(w, daytona.ErrInvalid)
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	attempted := false
	err = box.Terminal(ctx, func(pty service.Terminal) error {
		attempted = true
		upgrader := coretransport.NewUpgrader()
		upgrader.HandshakeTimeout = daytona.RemoteRequestTimeout
		socket, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return daytona.ErrInvalid
		}
		socket.SetReadLimit(daytona.WorkspaceFrameBytes)
		done := make(chan struct{}, 2)
		go func() { terminalInput(ctx, socket, pty); done <- struct{}{} }()
		go func() { terminalOutput(socket, pty); done <- struct{}{} }()
		stop := context.AfterFunc(ctx, func() { _ = socket.Close() })
		defer stop()
		<-done
		cancel()
		_ = socket.Close()
		<-done
		return nil
	})
	if !attempted && err != nil {
		sendError(w, err)
	}
}

// terminalInput forwards binary keystrokes and bounded JSON resize frames.
func terminalInput(ctx context.Context, socket *websocket.Conn, pty service.Terminal) {
	for {
		kind, data, err := socket.ReadMessage()
		if err != nil {
			return
		}
		if kind == websocket.BinaryMessage {
			if _, err := pty.Write(data); err != nil {
				return
			}
			continue
		}
		var size struct {
			Cols int `json:"cols"`
			Rows int `json:"rows"`
		}
		if json.Unmarshal(data, &size) != nil || size.Cols < 1 || size.Rows < 1 || size.Cols > 1000 || size.Rows > 1000 {
			return
		}
		if pty.Resize(ctx, size.Cols, size.Rows) != nil {
			return
		}
	}
}

// terminalOutput preserves arbitrary output bytes across WebSocket frames.
func terminalOutput(socket *websocket.Conn, pty service.Terminal) {
	buf := make([]byte, daytona.WorkspaceFrameBytes)
	for {
		n, err := pty.Read(buf)
		if n > 0 {
			_ = socket.SetWriteDeadline(time.Now().Add(daytona.RemoteRequestTimeout))
			if socket.WriteMessage(websocket.BinaryMessage, buf[:n]) != nil {
				return
			}
		}
		if err != nil {
			return
		}
	}
}
