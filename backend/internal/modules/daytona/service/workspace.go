package service

import (
	"context"
	"io"
	"path"
	"strings"
	"unicode/utf8"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
)

// Workspace runs interactive operations against a live managed sandbox.
type Workspace struct {
	Service *Service
	Caller  coreaccess.Caller
	ID      string
}

// WorkspaceRemote opens a sandbox for the duration of one operation.
type WorkspaceRemote interface {
	WithWorkspace(context.Context, daytona.Connection, string, string, func(WorkspaceTools) error) error
}

// WorkspaceTools operates exclusively inside the selected sandbox.
type WorkspaceTools interface {
	List(context.Context, string) ([]FileEntry, error)
	Read(context.Context, string) (string, error)
	Write(context.Context, string, string) error
	Preview(context.Context, int) (PreviewLink, error)
	Terminal(context.Context, func(Terminal) error) error
}

// Terminal represents one interactive PTY owned by the current request.
type Terminal interface {
	io.ReadWriter
	Resize(context.Context, int, int) error
}

// FileEntry describes one immediate child of a directory.
type FileEntry struct {
	Name  string `json:"name"`
	IsDir bool   `json:"isDir"`
	Size  int64  `json:"size"`
}

// PreviewLink carries a temporary bearer URL and its expiry in Unix milliseconds.
type PreviewLink struct {
	URL       string `json:"url"`
	ExpiresAt int64  `json:"expiresAt"`
}

// run uses the same ownership and installation checks as lifecycle mutations.
func (w Workspace) run(ctx context.Context, action string, use func(WorkspaceTools) error) (err error) {
	s := w.Service
	found, err := s.lifecycle.resolve(ctx, w.Caller, w.ID, action)
	defer func() {
		s.audit.record(context.WithoutCancel(ctx), w.Caller, action, sandboxTarget(w.ID, ""), recordProject(found.record), err)
	}()
	if err != nil {
		return err
	}
	if !found.viewer.state.Limits.Enabled {
		return daytona.ErrDisabled
	}
	if found.remote.ID != w.ID || !found.sandbox.Managed {
		return daytona.ErrForeign
	}
	if found.record != nil && found.record.ChatID != "" {
		conn, state, err := (chatPolicy{s}).checkChat(ctx, w.Caller, found.record.ProjectID)
		if err != nil {
			return err
		}
		if conn != found.conn || state.InstanceID != found.viewer.state.InstanceID {
			return daytona.ErrForeign
		}
	}
	if found.remote.State != daytona.StateStarted {
		return daytona.ErrState
	}
	remote, ok := s.remote.(WorkspaceRemote)
	if !ok {
		return daytona.ErrRemoteUnavailable
	}
	return remote.WithWorkspace(ctx, found.conn, w.ID, found.viewer.state.InstanceID, use)
}

// validPath rejects ambiguous paths before a toolbox call.
func validPath(name string) bool {
	return path.IsAbs(name) && path.Clean(name) == name && utf8.ValidString(name) && !strings.ContainsRune(name, 0)
}

// List returns the immediate entries of a directory.
func (w Workspace) List(ctx context.Context, name string) ([]FileEntry, error) {
	if name == "" {
		name = "/"
	}
	if !validPath(name) {
		return nil, daytona.ErrInvalid
	}
	var entries []FileEntry
	err := w.run(ctx, daytona.WorkspaceList, func(t WorkspaceTools) error {
		var err error
		entries, err = t.List(ctx, name)
		return err
	})
	return entries, err
}

// Read returns bounded UTF-8 text without binary substitutions.
func (w Workspace) Read(ctx context.Context, name string) (string, error) {
	if !validPath(name) || name == "/" {
		return "", daytona.ErrInvalid
	}
	var content string
	err := w.run(ctx, daytona.WorkspaceRead, func(t WorkspaceTools) error {
		var err error
		content, err = t.Read(ctx, name)
		if err == nil && !editorText(content) {
			return daytona.ErrInvalid
		}
		return err
	})
	if err != nil {
		return "", err
	}
	return content, nil
}

// editorText bounds the editor and excludes binary files.
func editorText(content string) bool {
	return len(content) <= daytona.WorkspaceFileBytes && utf8.ValidString(content) && !strings.ContainsRune(content, 0)
}

// Write replaces one file, including an explicitly empty file.
func (w Workspace) Write(ctx context.Context, name, content string) error {
	if !validPath(name) || name == "/" || !editorText(content) {
		return daytona.ErrInvalid
	}
	return w.run(ctx, daytona.WorkspaceWrite, func(t WorkspaceTools) error { return t.Write(ctx, name, content) })
}

// Preview requests a signed link for just one port.
func (w Workspace) Preview(ctx context.Context, port int) (PreviewLink, error) {
	if !daytona.ValidPort(port) {
		return PreviewLink{}, daytona.ErrInvalid
	}
	var link PreviewLink
	err := w.run(ctx, daytona.WorkspacePreview, func(t WorkspaceTools) error {
		var err error
		link, err = t.Preview(ctx, port)
		return err
	})
	return link, err
}

// Terminal keeps the session alive until the bridge exits.
func (w Workspace) Terminal(ctx context.Context, bridge func(Terminal) error) error {
	return w.run(ctx, daytona.WorkspaceTerminal, func(t WorkspaceTools) error { return t.Terminal(ctx, bridge) })
}
