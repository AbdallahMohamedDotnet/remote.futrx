package daytonaapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	sdk "go.daytona.com/sdk/v2"

	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
)

// AgentClient prepares agent runs using the parent client's connection pool.
type AgentClient struct {
	pool *http.Transport
}

// setupTransport allows only a delegated execution token at the regional toolbox.
type setupTransport struct {
	api    *routing
	apiKey daytona.Secret
	id     string
	token  daytona.Secret
}

// PrepareAgent prepares a persistent chat workspace. The caller must cancel ctx
// when the turn finishes, including on failure to launch SSH.
func (c *AgentClient) PrepareAgent(ctx context.Context, conn daytona.Connection, id string, spec daytona.AgentSetup) (daytona.AgentTarget, error) {
	var empty daytona.AgentTarget
	args, err := setupArguments(spec)
	if err != nil {
		return empty, err
	}
	target, err := url.Parse(conn.APIURL)
	if err != nil || target.Host == "" || !regexp.MustCompile(`^[A-Za-z0-9_-]+$`).MatchString(id) {
		return empty, daytona.ErrRemoteRejected
	}
	home, _ := url.Parse(sdk.DefaultAPIURL)
	route := &setupTransport{api: newRouting(c.pool, target, home), apiKey: conn.APIKey, id: id}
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
		return empty, failure(err)
	}
	active, cancel := context.WithCancel(ctx)
	result, err := prepareTurn(active, client, route, args, spec.Progress)
	if err != nil || ctx.Err() != nil {
		cancel()
		_ = client.Close()
		if ctx.Err() != nil {
			return empty, ctx.Err()
		}
		return empty, err
	}
	context.AfterFunc(ctx, func() { cancel(); _ = client.Close() })
	return result, nil
}

// prepareTurn uses the gateway of this sandbox's region and issues the SSH
// credential last so installation time does not consume its lifetime.
func prepareTurn(ctx context.Context, client *sdk.Client, route *setupTransport, args []string, progress func(string)) (daytona.AgentTarget, error) {
	var empty daytona.AgentTarget
	sb, err := client.Get(ctx, route.id, nil)
	if err != nil {
		return empty, failure(err)
	}
	if sb.ID() != route.id {
		return empty, daytona.ErrRemoteRejected
	}
	token, err := setupToken(ctx, sb, "toolbox:exec")
	if err != nil {
		return empty, err
	}
	if token == route.apiKey.Reveal() {
		return empty, daytona.ErrRemoteRejected
	}
	route.token = daytona.Secret(token)
	sb, err = client.Get(ctx, route.id, &sdk.GetSandboxOptions{AccessToken: token})
	if err != nil {
		return empty, failure(err)
	}
	info := sb.Info()
	if sb.ID() != route.id || info.SSHGatewayHost == "" || info.SSHGatewayPort < 1 || info.SSHGatewayPort > 65535 {
		return empty, errors.New("Daytona did not provide the sandbox SSH gateway.")
	}
	if _, err = sb.ResetIdleTimer(ctx); err != nil {
		return empty, failure(err)
	}
	go maintainActivity(ctx, sb)
	home, err := setupWorkspace(ctx, sb, args, progress)
	if err != nil {
		return empty, err
	}
	user, err := setupToken(ctx, sb, "ssh")
	if err != nil {
		return empty, err
	}
	if user == route.apiKey.Reveal() {
		return empty, daytona.ErrRemoteRejected
	}
	return daytona.AgentTarget{Host: info.SSHGatewayHost, Port: info.SSHGatewayPort, User: daytona.Secret(sb.ID() + "#" + user), Home: home, Workspace: path.Join(home, "futrx-workspace")}, nil
}

// maintainActivity retries on each tick, even during silent SSH commands.
func maintainActivity(ctx context.Context, sb *sdk.Sandbox) {
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_, _ = sb.ResetIdleTimer(ctx)
		}
	}
}

// setupToken refuses a wider grant than requested.
func setupToken(ctx context.Context, sb *sdk.Sandbox, operation string) (string, error) {
	token, err := sb.CreateAccessToken(ctx, &sdk.CreateAccessTokenOptions{Operations: []string{operation}, Ports: []int{}, TTL: 15 * time.Minute})
	if err != nil {
		return "", failure(err)
	}
	// Daytona distinguishes unrestricted ports (null) from no ports ([]).
	if token.TokenType != "Bearer" || token.AccessToken == "" ||
		strings.ContainsAny(token.AccessToken, " \t\r\n\x00") || !token.ExpiresAt.After(time.Now()) ||
		!slices.Equal(token.Operations, []string{operation}) || token.Ports == nil || len(token.Ports) != 0 {
		return "", daytona.ErrRemoteRejected
	}
	return token.AccessToken, nil
}

// RoundTrip keeps API traffic on the configured route. Toolbox destinations
// come from the API and may use another HTTPS host in the sandbox's region.
func (r *setupTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Header.Get("Authorization") == "Bearer "+r.apiKey.Reveal() && strings.HasPrefix(req.URL.Path, "/sandboxes/") {
		return r.api.RoundTrip(req)
	}
	u := req.URL
	// A regional proxy can serve the sandbox directly or under a base path.
	_, suffix, scoped := strings.Cut(u.Path, "/"+r.id+"/processes")
	if r.token == "" || req.Header.Get("Authorization") != "Bearer "+r.token.Reveal() || u.User != nil ||
		!scoped || (suffix != "" && !strings.HasPrefix(suffix, "/")) || path.Clean(u.Path) != u.Path ||
		(u.Scheme != "https" && (u.Host != r.api.target.Host || u.Scheme != r.api.target.Scheme)) {
		closeBody(req)
		return nil, errors.New("unexpected Daytona toolbox destination")
	}
	return r.api.base.RoundTrip(req)
}
