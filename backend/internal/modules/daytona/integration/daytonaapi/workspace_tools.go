package daytonaapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"

	sdk "go.daytona.com/sdk/v2"

	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona/service"
)

// WorkspaceClient shares the parent client's pool across workspace requests.
type WorkspaceClient struct {
	pool *http.Transport
}

// workspaceTools holds one request's sandbox and scoped toolbox route.
type workspaceTools struct {
	client   *sdk.Client
	box      *sdk.Sandbox
	route    *workspaceRoute
	instance string
}

// workspaceRoute keeps project credentials off the regional toolbox.
type workspaceRoute struct {
	api   *routing
	id    string
	key   daytona.Secret
	token daytona.Secret
	scope *regexp.Regexp
}

// workspaceTerminal adapts the SDK's resize operation.
type workspaceTerminal struct{ *sdk.PTYConnection }

// WithWorkspace rechecks the live installation before issuing any grants.
func (c *WorkspaceClient) WithWorkspace(ctx context.Context, conn daytona.Connection, id, instance string, use func(service.WorkspaceTools) error) error {
	target, err := url.Parse(conn.APIURL)
	if err != nil || target.Host == "" || !daytona.ValidID(id) || !regexp.MustCompile(`^[A-Za-z0-9_-]+$`).MatchString(id) || instance == "" {
		return daytona.ErrRemoteRejected
	}
	home, _ := url.Parse(sdk.DefaultAPIURL)
	route := &workspaceRoute{api: newRouting(c.pool, target, home), id: id, key: conn.APIKey}
	disabled := false
	client, err := sdk.New(
		sdk.WithAPIKey(conn.APIKey.Reveal()),
		sdk.WithHTTPClient(&http.Client{Transport: route, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}),
		sdk.WithRequestTimeout(daytona.RemoteRequestTimeout),
		sdk.WithMaxResponseBytes(daytona.RemoteMaxResponseSize),
		sdk.WithLogger(slog.New(slog.DiscardHandler)),
		sdk.WithSandboxEvents(sdk.SandboxEventsConfig{Enabled: &disabled}),
	)
	if err != nil {
		return failure(err)
	}
	defer func() { _ = client.Close() }()
	t := &workspaceTools{client: client, route: route, instance: instance}
	if err := t.open(ctx, nil); err != nil {
		return err
	}
	return use(t)
}

// open verifies both the initial lookup and any delegated handle.
func (t *workspaceTools) open(ctx context.Context, opts *sdk.GetSandboxOptions) error {
	box, err := t.client.Get(ctx, t.route.id, opts)
	if err != nil {
		return failure(err)
	}
	info := box.Info()
	if box.ID() != t.route.id || info.Labels[daytona.LabelInstance] != t.instance {
		return daytona.ErrForeign
	}
	if daytona.SandboxState(info.State) != daytona.StateStarted {
		return daytona.ErrState
	}
	t.box = box
	return nil
}

// delegate grants only the requested operation, never preview access.
func (t *workspaceTools) delegate(ctx context.Context, operation string) error {
	token, err := setupToken(ctx, t.box, operation)
	if err != nil {
		return err
	}
	if token == t.route.key.Reveal() {
		return daytona.ErrRemoteRejected
	}
	t.route.token = daytona.Secret(token)
	// A proxy may add a regional base path. Match the entire sandbox-relative
	// suffix so an ID in the base path cannot authorize a different route.
	resource := `files(/download|/upload)?`
	if operation == "toolbox:exec" {
		resource = `processes(/[^/]+(/logs|/attach|/resize|/signals)?)?`
	}
	t.route.scope = regexp.MustCompile("/" + regexp.QuoteMeta(t.route.id) + "/" + resource + "$")
	return t.open(ctx, &sdk.GetSandboxOptions{AccessToken: token})
}

// RoundTrip allows only delegated requests for the chosen sandbox and resource.
func (r *workspaceRoute) RoundTrip(req *http.Request) (*http.Response, error) {
	u := req.URL
	sandbox := "/sandboxes/" + r.id
	if req.Header.Get("Authorization") == "Bearer "+r.key.Reveal() && (u.Path == sandbox || strings.HasPrefix(u.Path, sandbox+"/")) {
		return r.api.RoundTrip(req)
	}
	if r.token == "" || req.Header.Get("Authorization") != "Bearer "+r.token.Reveal() || u.User != nil || path.Clean(u.Path) != u.Path ||
		r.scope == nil || !r.scope.MatchString(u.Path) || strings.Contains(strings.ToLower(u.EscapedPath()), "%2f") ||
		(u.Scheme != "https" && (u.Host != r.api.target.Host || u.Scheme != r.api.target.Scheme)) {
		closeBody(req)
		return nil, daytona.ErrRemoteRejected
	}
	return r.api.base.RoundTrip(req)
}

// List requests just the immediate children.
func (t *workspaceTools) List(ctx context.Context, name string) ([]service.FileEntry, error) {
	if err := t.delegate(ctx, "toolbox:fs"); err != nil {
		return nil, err
	}
	page, err := t.box.FS().List(ctx, name, &sdk.ListFilesOptions{Depth: 1})
	if err != nil {
		return nil, failure(err)
	}
	out := make([]service.FileEntry, 0, len(page.Items))
	for _, f := range page.Items {
		out = append(out, service.FileEntry{Name: f.Name, IsDir: f.IsDir, Size: f.Size})
	}
	return out, nil
}

// Read bounds the transfer before the service validates text encoding.
func (t *workspaceTools) Read(ctx context.Context, name string) (string, error) {
	if err := t.delegate(ctx, "toolbox:fs"); err != nil {
		return "", err
	}
	data, err := t.box.FS().ReadFile(ctx, name, &sdk.ReadFileOptions{MaxResponseBytes: daytona.WorkspaceFileBytes})
	if errors.Is(err, sdk.ErrPayloadTooLarge) {
		return "", daytona.ErrInvalid
	}
	return string(data), failure(err)
}

// Write uploads the validated editor buffer.
func (t *workspaceTools) Write(ctx context.Context, name, data string) error {
	if err := t.delegate(ctx, "toolbox:fs"); err != nil {
		return err
	}
	return failure(t.box.FS().WriteText(ctx, name, data, nil))
}

// Preview issues one short-lived signed link.
func (t *workspaceTools) Preview(ctx context.Context, port int) (service.PreviewLink, error) {
	link, err := t.box.Ports().SignedPreviewLink(ctx, port, &sdk.SignedPreviewLinkOptions{ExpiresIn: daytona.WorkspacePreviewTTL})
	if err != nil {
		return service.PreviewLink{}, failure(err)
	}
	return service.PreviewLink{URL: link.URL, ExpiresAt: link.ExpiresAt.UnixMilli()}, nil
}

// Terminal tears down the process even after the browser disconnects.
func (t *workspaceTools) Terminal(ctx context.Context, bridge func(service.Terminal) error) error {
	if err := t.delegate(ctx, "toolbox:exec"); err != nil {
		return err
	}
	pty, err := t.box.PTY().Create(ctx, "", nil)
	if err != nil {
		return failure(err)
	}
	defer func() {
		_ = pty.Close()
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), daytona.RemoteRequestTimeout)
		defer cancel()
		_ = t.box.PTY().Delete(cleanup, pty.Handle().ID())
	}()
	return bridge(workspaceTerminal{pty})
}

// Resize applies dimensions checked by the WebSocket bridge.
func (p workspaceTerminal) Resize(ctx context.Context, cols, rows int) error {
	return failure(p.PTYConnection.Resize(ctx, sdk.TerminalSize{Cols: cols, Rows: rows}))
}
