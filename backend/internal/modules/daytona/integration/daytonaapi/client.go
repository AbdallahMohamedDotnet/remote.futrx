// Package daytonaapi is the Daytona module's integration with Daytona's API.
// It is the only package that imports Daytona's Go SDK. It keeps no state
// about connections: every call is given the connection to use, and the key
// in it can only ever be sent to that connection's address.
package daytonaapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"time"

	sdk "go.daytona.com/sdk/v2"

	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
)

// Client calls Daytona's API. Calls share one connection pool, owned by the
// Client, and build a short-lived SDK client each.
type Client struct {
	WorkspaceClient
	AgentClient
	pool *http.Transport
}

// codePattern is what a Daytona error code must look like to be reported.
var codePattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,63}$`)

// New returns a Client with its own connection pool.
func New() *Client {
	pool := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: daytona.RemoteRequestTimeout,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          16,
		IdleConnTimeout:       90 * time.Second,
	}
	return &Client{pool: pool, AgentClient: AgentClient{pool: pool}, WorkspaceClient: WorkspaceClient{pool: pool}}
}

// CurrentKey describes the key the connection uses.
func (c *Client) CurrentKey(ctx context.Context, conn daytona.Connection) (daytona.KeyInfo, error) {
	var info daytona.KeyInfo
	err := c.call(conn, func(client *sdk.Client) error {
		key, err := client.CurrentAPIKey(ctx)
		if err != nil {
			return err
		}
		info = daytona.KeyInfo{
			ProjectID:   key.ProjectID,
			ProjectName: key.Context.ProjectName,
			Permissions: append([]string{}, key.ProjectPermissions...),
		}
		return nil
	})
	return info, err
}

// Budget reads the project's monthly budget.
func (c *Client) Budget(ctx context.Context, conn daytona.Connection) (daytona.Budget, error) {
	var budget daytona.Budget
	err := c.call(conn, func(client *sdk.Client) error {
		remote, err := client.ProjectBudget(ctx)
		if err != nil {
			return err
		}
		budget = daytona.Budget{
			MonthlyLimitCents: remote.MonthlyLimitCents,
			SpentCents:        remote.SpentCents,
			PeriodStart:       millis(remote.PeriodStartDate),
			EvaluatedAt:       millis(remote.EvaluatedAt),
			ExceededAt:        millis(remote.ExceededAt),
			StopAt:            millis(remote.StopAt),
		}
		return nil
	})
	return budget, err
}

// Images lists the images of the project, up to daytona.MaxImages.
func (c *Client) Images(ctx context.Context, conn daytona.Connection) ([]daytona.Image, error) {
	images := []daytona.Image{}
	err := c.call(conn, func(client *sdk.Client) error {
		options := &sdk.ListImagesOptions{Limit: 100, Platform: sdk.ImagePlatformAny}
		for image, err := range client.Images().ListAll(ctx, options) {
			if err != nil {
				return err
			}
			images = append(images, imageOf(image))
			if len(images) >= daytona.MaxImages {
				break
			}
		}
		return nil
	})
	return images, err
}

// Image reads one image by ID or name.
func (c *Client) Image(ctx context.Context, conn daytona.Connection, ref string) (daytona.Image, error) {
	var image daytona.Image
	err := c.call(conn, func(client *sdk.Client) error {
		remote, err := client.Images().Get(ctx, ref, nil)
		if err != nil {
			return err
		}
		image = imageOf(*remote)
		return nil
	})
	return image, err
}

// Create asks Daytona to create a sandbox and returns without waiting for it
// to start. Resources are reserved at the size limits allow and capped at the
// same size, because Daytona's default caps are far larger. The sandbox is
// persistent, pauses when idle and after a day, and cannot wake itself.
func (c *Client) Create(ctx context.Context, conn daytona.Connection, req daytona.RemoteCreate) (daytona.RemoteSandbox, error) {
	var created daytona.RemoteSandbox
	err := c.call(conn, func(client *sdk.Client) error {
		memory, disk := float64(req.MemoryGiB), float64(req.DiskGiB)
		persistent, wake := true, false
		options := &sdk.CreateOptions{
			Name:           req.Name,
			Labels:         req.Labels,
			Wait:           sdk.NoWait,
			IdempotencyKey: req.Key,
			Persistent:     &persistent,
			Resources: &sdk.Resources{
				CPU: req.CPU, CPUMax: &req.CPU,
				MemoryGiB: memory, MemoryMaxGiB: &memory,
				DiskGiB: disk, DiskMaxGiB: &disk,
			},
			LifecyclePolicy: &sdk.LifecyclePolicyOptions{
				Timeout:       daytona.SandboxLifetime,
				OnTimeout:     sdk.LifecycleActionPause,
				IdleExpiry:    time.Duration(req.IdleMinutes) * time.Minute,
				OnIdleTimeout: sdk.LifecycleActionPause,
				WakeOnRequest: &wake,
			},
		}
		if req.Network.BlockAll {
			blockAll := true
			domains := append([]string{}, req.Network.AllowDomains...)
			options.NetworkPolicy = &sdk.NetworkPolicySpec{
				BlockAll:     &blockAll,
				AllowCIDRs:   append([]string{}, req.Network.AllowCIDRs...),
				AllowDomains: &domains,
			}
		}
		sandbox, err := client.Create(ctx, req.Image, options)
		// Once Daytona has accepted the sandbox the handle is returned even
		// when a later step failed, and the sandbox exists.
		if sandbox != nil {
			created = remoteSandbox(sandbox.Info())
			return nil
		}
		return err
	})
	return created, err
}

// Get reads one sandbox.
func (c *Client) Get(ctx context.Context, conn daytona.Connection, id string) (daytona.RemoteSandbox, error) {
	var found daytona.RemoteSandbox
	err := c.call(conn, func(client *sdk.Client) error {
		sandbox, err := client.Get(ctx, id, nil)
		if err != nil {
			return err
		}
		found = remoteSandbox(sandbox.Info())
		return nil
	})
	return found, err
}

// Search lists sandboxes whose labels match, newest first.
func (c *Client) Search(ctx context.Context, conn daytona.Connection, query daytona.RemoteSearch) (daytona.RemoteSandboxes, error) {
	var page daytona.RemoteSandboxes
	err := c.call(conn, func(client *sdk.Client) error {
		result, err := client.Search(ctx, &sdk.SearchSandboxesOptions{Labels: query.Labels, Limit: query.Limit, Cursor: query.Cursor})
		if err != nil {
			return err
		}
		page.NextCursor = result.NextCursor
		page.Sandboxes = make([]daytona.RemoteSandbox, 0, len(result.Items))
		for _, sandbox := range result.Items {
			page.Sandboxes = append(page.Sandboxes, remoteSandbox(sandbox.Info()))
		}
		return nil
	})
	return page, err
}

// Start asks Daytona to start a stopped sandbox, without waiting for it.
func (c *Client) Start(ctx context.Context, conn daytona.Connection, id string) error {
	return c.call(conn, func(client *sdk.Client) error {
		return client.Start(ctx, id, &sdk.LifecycleWaitOptions{Timeout: sdk.NoWait})
	})
}

// Stop asks Daytona to stop a sandbox, without waiting for it.
func (c *Client) Stop(ctx context.Context, conn daytona.Connection, id string) error {
	return c.call(conn, func(client *sdk.Client) error {
		return client.Stop(ctx, id, &sdk.LifecycleWaitOptions{Timeout: sdk.NoWait})
	})
}

// Pause asks Daytona to pause a sandbox, without waiting for it.
func (c *Client) Pause(ctx context.Context, conn daytona.Connection, id string) error {
	return c.call(conn, func(client *sdk.Client) error {
		return client.Pause(ctx, id, &sdk.LifecycleWaitOptions{Timeout: sdk.NoWait})
	})
}

// Resume asks Daytona to resume a paused sandbox, without waiting for it.
func (c *Client) Resume(ctx context.Context, conn daytona.Connection, id string) error {
	return c.call(conn, func(client *sdk.Client) error {
		return client.Resume(ctx, id, &sdk.LifecycleWaitOptions{Timeout: sdk.NoWait})
	})
}

// Delete asks Daytona to delete a sandbox, without waiting for it.
func (c *Client) Delete(ctx context.Context, conn daytona.Connection, id string) error {
	return c.call(conn, func(client *sdk.Client) error {
		return client.Delete(ctx, id, &sdk.LifecycleWaitOptions{Timeout: sdk.NoWait})
	})
}

// SetSecret writes a project secret, replacing one of the same name. Daytona
// sends its value only to the allowed hosts and never returns it. The
// description is always given, so Daytona does not read the old secret first.
func (c *Client) SetSecret(ctx context.Context, conn daytona.Connection, secret daytona.RemoteSecret) error {
	return c.call(conn, func(client *sdk.Client) error {
		_, err := client.Secrets().Set(ctx, secret.Name, secret.Value.Reveal(), &sdk.SetSecretOptions{
			AllowedDomains: append([]string{}, secret.AllowedDomains...),
			Description:    &secret.Description,
			IfNotExists:    secret.CreateOnly,
		})
		return err
	})
}

// SecretDescription reads the description of a project secret, and whether the
// secret exists. Daytona never returns the value.
func (c *Client) SecretDescription(ctx context.Context, conn daytona.Connection, name string) (string, bool, error) {
	description, found := "", false
	err := c.call(conn, func(client *sdk.Client) error {
		secret, err := client.Secrets().Get(ctx, name)
		if errors.Is(err, sdk.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		found = true
		if secret.Description != nil {
			description = *secret.Description
		}
		return nil
	})
	return description, found, err
}

// DeleteSecret deletes a project secret. A secret Daytona does not have is
// reported as daytona.ErrNotFound.
func (c *Client) DeleteSecret(ctx context.Context, conn daytona.Connection, name string) error {
	return c.call(conn, func(client *sdk.Client) error {
		return client.Secrets().Delete(ctx, name)
	})
}

// SandboxSecrets reads the project secrets attached to a sandbox, with the
// token the next change must carry. A sandbox Daytona does not have is
// reported as daytona.ErrNotFound.
func (c *Client) SandboxSecrets(ctx context.Context, conn daytona.Connection, id string) (daytona.SandboxSecrets, error) {
	var found daytona.SandboxSecrets
	err := c.call(conn, func(client *sdk.Client) error {
		sandbox, err := client.Get(ctx, id, nil)
		if err != nil {
			return err
		}
		info, err := sandbox.GetSecrets(ctx)
		if err != nil {
			return err
		}
		found.ETag = info.ETag
		found.Attachments = []daytona.SecretAttachment{}
		if len(info.Bindings) == len(info.Secrets) {
			for _, binding := range info.Bindings {
				found.Attachments = append(found.Attachments, daytona.SecretAttachment{Name: binding.Name, Env: binding.Env})
			}
			return nil
		}
		for _, name := range info.Secrets {
			found.Attachments = append(found.Attachments, daytona.SecretAttachment{Name: name})
		}
		return nil
	})
	return found, err
}

// SetSandboxSecrets replaces what is attached to a sandbox. etag is the token
// of the read it is based on; a change made since is daytona.ErrRemoteStale.
func (c *Client) SetSandboxSecrets(ctx context.Context, conn daytona.Connection, id string, attachments []daytona.SecretAttachment, etag string) error {
	return c.call(conn, func(client *sdk.Client) error {
		sandbox, err := client.Get(ctx, id, nil)
		if err != nil {
			return err
		}
		wanted := make([]sdk.SandboxSecretAttachment, 0, len(attachments))
		for _, attachment := range attachments {
			wanted = append(wanted, sdk.SandboxSecretAttachment{Name: attachment.Name, Env: attachment.Env})
		}
		_, err = sandbox.ReplaceSecretAttachments(ctx, wanted, &sdk.IfMatchOptions{IfMatch: etag})
		return err
	})
}

// SSHGateway reads the SSH gateway Daytona names in its public configuration.
// The request carries no API key, goes only to the connection's address, and
// follows no redirect. An address without a gateway is not an error: the host
// is empty.
func (c *Client) SSHGateway(ctx context.Context, conn daytona.Connection) (string, int, error) {
	target, err := url.Parse(conn.APIURL)
	if err != nil || target.Host == "" {
		return "", 0, &daytona.RemoteError{Kind: daytona.ErrRemoteRejected}
	}
	home, err := url.Parse(sdk.DefaultAPIURL)
	if err != nil {
		return "", 0, &daytona.RemoteError{Kind: daytona.ErrRemoteRejected}
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, home.JoinPath(daytona.ConfigPath).String(), nil)
	if err != nil {
		return "", 0, &daytona.RemoteError{Kind: daytona.ErrRemoteRejected}
	}
	request.Header.Set("Accept", "application/json")
	client := &http.Client{
		Transport:     newRouting(c.pool, target, home),
		Timeout:       daytona.RemoteRequestTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	response, err := client.Do(request)
	if err != nil {
		return "", 0, &daytona.RemoteError{Kind: daytona.ErrRemoteUncertain}
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return "", 0, &daytona.RemoteError{Kind: configFailure(response.StatusCode)}
	}
	var config struct {
		SSHGateway *struct {
			Host string `json:"host"`
			Port int    `json:"port"`
		} `json:"ssh_gateway"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, daytona.RemoteMaxResponseSize)).Decode(&config); err != nil {
		return "", 0, &daytona.RemoteError{Kind: daytona.ErrRemoteUncertain}
	}
	if config.SSHGateway == nil {
		return "", 0, nil
	}
	return config.SSHGateway.Host, config.SSHGateway.Port, nil
}

// call builds an SDK client for conn, runs do with it, closes it, and turns
// any failure into a daytona.RemoteError.
func (c *Client) call(conn daytona.Connection, do func(*sdk.Client) error) error {
	target, err := url.Parse(conn.APIURL)
	if err != nil || target.Host == "" {
		return &daytona.RemoteError{Kind: daytona.ErrRemoteRejected}
	}
	home, err := url.Parse(sdk.DefaultAPIURL)
	if err != nil {
		return &daytona.RemoteError{Kind: daytona.ErrRemoteRejected}
	}
	disabled := false
	client, err := sdk.New(
		sdk.WithAPIKey(conn.APIKey.Reveal()),
		sdk.WithHTTPClient(&http.Client{Transport: newRouting(c.pool, target, home)}),
		sdk.WithRequestTimeout(daytona.RemoteRequestTimeout),
		sdk.WithMaxResponseBytes(daytona.RemoteMaxResponseSize),
		sdk.WithLogger(slog.New(slog.DiscardHandler)),
		sdk.WithSandboxEvents(sdk.SandboxEventsConfig{Enabled: &disabled}),
	)
	if err != nil {
		return failure(err)
	}
	defer func() { _ = client.Close() }()
	return failure(do(client))
}

// failure maps an SDK error to a RemoteError of the module's kinds. Neither
// the SDK's message, which can quote an address or a key, nor the SDK's error
// is kept.
func failure(err error) error {
	if err == nil {
		return nil
	}
	var detail *sdk.Error
	if !errors.As(err, &detail) {
		return &daytona.RemoteError{Kind: daytona.ErrRemoteUncertain}
	}
	code := ""
	if codePattern.MatchString(detail.Code) {
		code = detail.Code
	}
	return &daytona.RemoteError{Kind: kindOf(detail), Code: code}
}

// kindOf chooses the module's error kind for an SDK error by its status. An
// error the SDK made itself carries no answer from Daytona, so whether the
// request took effect is unknown, except for a redirect, which was not
// followed and so did nothing.
func kindOf(detail *sdk.Error) error {
	status := detail.StatusCode
	if detail.Source == sdk.SourceSDK {
		if status >= 300 && status < 400 {
			return daytona.ErrRemoteUnavailable
		}
		return daytona.ErrRemoteUncertain
	}
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return daytona.ErrDaytonaCredentials
	case status == http.StatusNotFound && detail.Source == sdk.SourceAPI:
		return daytona.ErrNotFound
	case status == http.StatusNotFound:
		// Not Daytona's own answer: a proxy, or a wrong address. Nothing says
		// the sandbox is gone.
		return daytona.ErrRemoteUnavailable
	case status == http.StatusConflict:
		return daytona.ErrRemoteConflict
	case status == http.StatusPreconditionFailed && detail.Code == "SECRET_ALREADY_EXISTS":
		return daytona.ErrSecretNameTaken
	case status == http.StatusPreconditionFailed:
		return daytona.ErrRemoteStale
	case status == http.StatusPaymentRequired:
		return daytona.ErrRemoteBudget
	case status == http.StatusTooManyRequests:
		return daytona.ErrRemoteRateLimit
	case status >= 400 && status < 500:
		return daytona.ErrRemoteRejected
	case status == http.StatusInternalServerError, status == http.StatusBadGateway, status == http.StatusGatewayTimeout:
		return daytona.ErrRemoteUncertain
	case status >= 500:
		return daytona.ErrRemoteUnavailable
	}
	return daytona.ErrRemoteUncertain
}

// configFailure chooses the module's error kind for a refused read of
// Daytona's public configuration, by its status.
func configFailure(status int) error {
	switch {
	case status == http.StatusTooManyRequests:
		return daytona.ErrRemoteRateLimit
	case status >= 300 && status < 400, status >= 500:
		return daytona.ErrRemoteUnavailable
	}
	return daytona.ErrRemoteRejected
}

// remoteSandbox maps an SDK sandbox snapshot to the module's type.
func remoteSandbox(info sdk.SandboxInfo) daytona.RemoteSandbox {
	image := ""
	if info.Image != nil {
		image = info.Image.Name
		if image == "" {
			image = info.Image.ID
		}
	}
	labels := make(map[string]string, len(info.Labels))
	for key, value := range info.Labels {
		labels[key] = value
	}
	return daytona.RemoteSandbox{
		ID:        info.ID,
		Name:      info.Name,
		State:     daytona.SandboxState(info.State),
		Image:     image,
		CPU:       info.Resources.CPU,
		MemoryMiB: int64(info.Resources.MemoryGiB * daytona.MiBPerGiB),
		DiskMiB:   int64(info.Resources.DiskGiB * daytona.MiBPerGiB),
		Region:    info.Region,
		Labels:    labels,
		CreatedAt: valueOrZero(millis(info.CreatedAt)),
		UpdatedAt: valueOrZero(millis(info.UpdatedAt)),
		Error:     info.Error,
	}
}

// imageOf maps an SDK image to the module's type.
func imageOf(image sdk.Image) daytona.Image {
	return daytona.Image{
		ID:       image.ID,
		Name:     image.Name,
		Status:   string(image.Status),
		Platform: image.Platform,
		Default:  image.Default,
	}
}

// millis returns t in unix milliseconds, or nil for the zero time.
func millis(t time.Time) *int64 {
	if t.IsZero() {
		return nil
	}
	value := t.UnixMilli()
	return &value
}

// valueOrZero returns what value points at, or zero for nil.
func valueOrZero(value *int64) int64 {
	if value == nil {
		return 0
	}
	return *value
}
