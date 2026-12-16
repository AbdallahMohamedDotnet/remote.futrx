package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
)

// connections keeps the saved Daytona connection and checks it against
// Daytona. Every change to it goes through mu, so a verification and the
// change that follows it cannot interleave with another change.
type connections struct {
	store  Store
	remote Remote
	now    func() time.Time
	probe  probe
	mu     sync.Mutex
}

// info describes the saved connection, without its key.
func (c *connections) info(ctx context.Context) (daytona.ConnectionInfo, error) {
	conn, configured, err := c.store.Connection(ctx)
	if err != nil {
		return daytona.ConnectionInfo{}, err
	}
	if !configured {
		return describe(daytona.Connection{APIURL: daytona.DefaultAPIURL}, daytona.State{}), nil
	}
	state, err := c.store.State(ctx)
	if err != nil {
		return daytona.ConnectionInfo{}, err
	}
	return describe(conn, state), nil
}

// save verifies a change to the connection against Daytona and saves it.
// Nothing is saved when the check fails. An omitted address keeps the saved
// one; an omitted key keeps the saved key only while the address stays the
// same, so the saved key is never sent to a new host.
func (c *connections) save(ctx context.Context, update daytona.ConnectionUpdate) (daytona.ConnectionInfo, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	stored, have, err := c.store.Connection(ctx)
	if err != nil {
		return daytona.ConnectionInfo{}, err
	}
	rawURL := daytona.DefaultAPIURL
	if have {
		rawURL = stored.APIURL
	}
	if update.APIURL != nil {
		rawURL = *update.APIURL
	}
	address, err := daytona.NormalizeAPIURL(rawURL)
	if err != nil {
		return daytona.ConnectionInfo{}, err
	}
	key := ""
	if update.APIKey != nil {
		key = strings.TrimSpace(*update.APIKey)
	}
	if key == "" {
		keptAddress, _ := daytona.NormalizeAPIURL(stored.APIURL)
		if !have || keptAddress != address {
			return daytona.ConnectionInfo{}, fmt.Errorf("%w: enter the API key", daytona.ErrInvalid)
		}
		key = stored.APIKey.Reveal()
	} else if !daytona.ValidKey(key) {
		return daytona.ConnectionInfo{}, fmt.Errorf("%w: the API key must be %d to %d printable characters", daytona.ErrInvalid, daytona.MinKeyLength, daytona.MaxKeyLength)
	}
	candidate := daytona.Connection{APIURL: address, APIKey: daytona.Secret(key)}
	verifyCtx, cancel := context.WithTimeout(ctx, daytona.VerifyTimeout)
	defer cancel()
	found, err := c.remote.CurrentKey(verifyCtx, candidate)
	if err != nil {
		return daytona.ConnectionInfo{}, err
	}
	if missing := missingRequired(found.Permissions); len(missing) > 0 {
		return daytona.ConnectionInfo{}, fmt.Errorf("%w: the API key lacks the permissions %s", daytona.ErrInvalid, strings.Join(missing, ", "))
	}
	if found.ProjectID == "" {
		return daytona.ConnectionInfo{}, fmt.Errorf("%w: Daytona reports no project for this API key", daytona.ErrInvalid)
	}
	candidate.ProjectID = found.ProjectID
	candidate.CheckedAt = c.now().UnixMilli()
	state, err := c.store.State(ctx)
	if err != nil {
		return daytona.ConnectionInfo{}, err
	}
	if err := c.store.SaveConnection(ctx, candidate); err != nil {
		return daytona.ConnectionInfo{}, err
	}
	c.probe.reset()
	return describe(candidate, state), nil
}

// forget forgets the address and key. The identity, ledger, and limits stay,
// and nothing is changed in Daytona. The caller holds mu.
func (c *connections) forget(ctx context.Context) error {
	err := c.store.DeleteConnection(ctx)
	c.probe.reset()
	return err
}

// test checks the saved connection against Daytona and returns why the check
// failed, if it did. A passing check updates the time the connection was last
// checked.
func (c *connections) test(ctx context.Context) (daytona.TestResult, error) {
	result := daytona.TestResult{MissingPermissions: []string{}, CheckedAt: c.now().UnixMilli()}
	conn, configured, err := c.store.Connection(ctx)
	if err != nil {
		result.Reason = "The saved connection could not be read."
		return result, err
	}
	if !configured {
		result.Reason = daytona.ErrNotConfigured.Error()
		return result, daytona.ErrNotConfigured
	}
	verifyCtx, cancel := context.WithTimeout(ctx, daytona.VerifyTimeout)
	defer cancel()
	found, err := c.remote.CurrentKey(verifyCtx, conn)
	if err != nil {
		result.Reason = reasonFor(err)
		return result, err
	}
	result.ProjectID, result.ProjectName = found.ProjectID, found.ProjectName
	required := missingRequired(found.Permissions)
	result.MissingPermissions = append(required, missingOptional(found.Permissions)...)
	if len(required) > 0 {
		result.Reason = "The API key lacks the permissions " + strings.Join(required, ", ") + "."
		return result, daytona.ErrInvalid
	}
	result.OK = true
	c.mu.Lock()
	defer c.mu.Unlock()
	if current, ok, err := c.store.Connection(ctx); err == nil && ok && current.APIURL == conn.APIURL && current.APIKey == conn.APIKey {
		current.CheckedAt = result.CheckedAt
		_ = c.store.SaveConnection(ctx, current)
	}
	return result, nil
}

// reachable reports whether Daytona answers, from a cache that is at most a
// minute old. The probe reads the connection itself, after the cache's
// generation, so a connection changed meanwhile never leaves the old one's
// answer behind.
func (c *connections) reachable(ctx context.Context) (bool, string) {
	return c.probe.check(ctx, c.now(), func(probeCtx context.Context) error {
		conn, configured, err := c.store.Connection(probeCtx)
		if err != nil {
			return err
		}
		if !configured {
			return daytona.ErrNotConfigured
		}
		_, err = c.remote.CurrentKey(probeCtx, conn)
		return err
	})
}

// describe is what the API reports about a connection: its address and
// project, whether a key is saved, and the model keys and SSH host keys that
// belong to that address and project.
func describe(conn daytona.Connection, state daytona.State) daytona.ConnectionInfo {
	info := conn.Info(state.InstanceID)
	info.ModelKeys = state.ModelKeyInfos(conn.ProjectID)
	info.SSHHostKeys = state.HostKeyInfos(conn.APIURL)
	return info
}

// missingRequired lists the permissions Remote needs that the key lacks.
func missingRequired(granted []string) []string {
	missing := []string{}
	for _, name := range []string{daytona.PermissionReadSandboxes, daytona.PermissionWriteSandboxes, daytona.PermissionDeleteSandboxes, daytona.PermissionReadImages} {
		if !slices.Contains(granted, name) {
			missing = append(missing, name)
		}
	}
	return missing
}

// missingOptional lists the optional permissions the key lacks.
func missingOptional(granted []string) []string {
	missing := []string{}
	for _, name := range []string{daytona.PermissionReadSpending, daytona.PermissionReadSecrets, daytona.PermissionWriteSecrets, daytona.PermissionDeleteSecrets} {
		if !slices.Contains(granted, name) {
			missing = append(missing, name)
		}
	}
	return missing
}

// reasonFor is a fixed sentence for why a call to Daytona failed.
func reasonFor(err error) string {
	var failure *daytona.RemoteError
	switch {
	case errors.As(err, &failure):
		return failure.Kind.Error() + "."
	case errors.Is(err, daytona.ErrNotConfigured):
		return daytona.ErrNotConfigured.Error() + "."
	}
	return daytona.ErrRemoteUncertain.Error() + "."
}
