package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
)

// modelKeys hands model keys to Daytona as project secrets and forgets them
// again. Remote never keeps a key: it writes it straight to Daytona and keeps
// the name of the secret, the key's last characters, and a time. Every change
// runs under the connection's lock, so a key is saved whole or not at all
// against a connection change. Remote only ever changes a secret that carries
// its own description: a secret it did not create is left alone.
type modelKeys struct {
	store       Store
	remote      Remote
	connections *connections
	now         func() time.Time
}

// set writes the provider's key to Daytona, limited to the provider's host,
// and records it. A secret of that name that Remote did not create is not
// touched. A write that failed or may not have happened leaves the earlier
// record alone.
func (m *modelKeys) set(ctx context.Context, provider string, update daytona.ModelKeyUpdate) (daytona.ModelKeyInfo, error) {
	host, known := daytona.ProviderHost(provider)
	if !known {
		return daytona.ModelKeyInfo{}, daytona.ErrNotFound
	}
	key := daytona.Secret(strings.TrimSpace(update.APIKey.Reveal()))
	if !daytona.ValidKey(key.Reveal()) {
		return daytona.ModelKeyInfo{}, fmt.Errorf("%w: the key must be %d to %d printable characters", daytona.ErrInvalid, daytona.MinKeyLength, daytona.MaxKeyLength)
	}
	m.connections.mu.Lock()
	defer m.connections.mu.Unlock()
	// The change must finish even if the browser goes away.
	work, cancel := context.WithTimeout(context.WithoutCancel(ctx), daytona.MutationTimeout)
	defer cancel()
	conn, state, err := m.current(work, daytona.PermissionReadSecrets, daytona.PermissionWriteSecrets)
	if err != nil {
		return daytona.ModelKeyInfo{}, err
	}
	name := daytona.SecretName(state.InstanceID, provider)
	exists, err := m.ours(work, conn, state, name)
	if err != nil {
		return daytona.ModelKeyInfo{}, err
	}
	secret := daytona.RemoteSecret{
		Name: name, Value: key, AllowedDomains: []string{host},
		Description: daytona.SecretDescription(state.InstanceID), CreateOnly: !exists,
	}
	if err := m.remote.SetSecret(work, conn, secret); err != nil {
		if daytona.Uncertain(err) {
			m.noteUnconfirmed(work, conn, state, provider, name)
		}
		return daytona.ModelKeyInfo{}, plainName(err)
	}
	record := daytona.ModelKey{
		Provider: provider, SecretName: name, DaytonaProjectID: conn.ProjectID,
		KeyHint: key.Hint(), UpdatedAt: m.now().UnixMilli(),
	}
	err = m.store.UpdateState(work, func(state *daytona.State) error {
		*state = state.WithModelKey(record)
		return nil
	})
	if err != nil {
		return daytona.ModelKeyInfo{}, err
	}
	return daytona.ModelKeyInfo{Provider: provider, KeySet: true, KeyHint: record.KeyHint, UpdatedAt: record.UpdatedAt}, nil
}

// noteUnconfirmed records that a write whose answer was lost may have created
// the secret, so that disconnect looks for it. A provider that already has a
// record for the project is left alone: the secret was known before. Failing to
// save the note does not change the error the caller gets.
func (m *modelKeys) noteUnconfirmed(ctx context.Context, conn daytona.Connection, state daytona.State, provider, name string) {
	for _, key := range state.ModelKeys {
		if key.Provider == provider && key.DaytonaProjectID == conn.ProjectID {
			return
		}
	}
	record := daytona.ModelKey{
		Provider: provider, SecretName: name, DaytonaProjectID: conn.ProjectID,
		Unconfirmed: true, UpdatedAt: m.now().UnixMilli(),
	}
	_ = m.store.UpdateState(ctx, func(state *daytona.State) error {
		*state = state.WithModelKey(record)
		return nil
	})
}

// remove deletes the provider's secret from Daytona, even when Remote has no
// record, since an earlier answer may have been lost, and then forgets the
// record. A secret Daytona does not have counts as deleted, and one Remote did
// not create is left alone.
func (m *modelKeys) remove(ctx context.Context, provider string) error {
	if _, known := daytona.ProviderHost(provider); !known {
		return daytona.ErrNotFound
	}
	m.connections.mu.Lock()
	defer m.connections.mu.Unlock()
	work, cancel := context.WithTimeout(context.WithoutCancel(ctx), daytona.MutationTimeout)
	defer cancel()
	conn, state, err := m.current(work, daytona.PermissionReadSecrets, daytona.PermissionDeleteSecrets)
	if err != nil {
		return err
	}
	if err := m.removeSecret(work, conn, state, daytona.SecretName(state.InstanceID, provider)); err != nil {
		return err
	}
	return m.forget(work, conn, provider)
}

// disconnect tries to delete the secret of every model key recorded for the
// connection's Daytona project, then forgets the connection whatever came of
// it. It returns the names of the secrets that were not confirmed deleted; their
// records stay, so connecting the same project again finds them. Only a failure
// to forget the connection is an error. The whole attempt is bounded.
func (m *modelKeys) disconnect(ctx context.Context) ([]string, error) {
	m.connections.mu.Lock()
	defer m.connections.mu.Unlock()
	remaining := []string{}
	work, cancel := context.WithTimeout(context.WithoutCancel(ctx), daytona.MutationTimeout)
	defer cancel()
	conn, configured, err := m.store.Connection(work)
	if err == nil && configured {
		var state daytona.State
		if state, err = m.store.State(work); err == nil {
			for _, key := range state.ModelKeys {
				if key.DaytonaProjectID != conn.ProjectID {
					continue
				}
				err := m.removeSecret(work, conn, state, key.SecretName)
				if err == nil {
					err = m.forget(work, conn, key.Provider)
				}
				if err != nil {
					remaining = append(remaining, key.SecretName)
				}
			}
		}
	}
	return remaining, m.connections.forget(context.WithoutCancel(ctx))
}

// removeSecret deletes one of Remote's own secrets. A secret Daytona refuses to
// delete because sandboxes still use it is first detached from this
// installation's sandboxes in the project, then deleted once more. A secret
// that is not there counts as deleted. A secret Remote did not create is left
// alone.
func (m *modelKeys) removeSecret(ctx context.Context, conn daytona.Connection, state daytona.State, name string) error {
	exists, err := m.ours(ctx, conn, state, name)
	if err != nil || !exists {
		return err
	}
	err = m.remote.DeleteSecret(ctx, conn, name)
	if errors.Is(err, daytona.ErrRemoteConflict) {
		if err = m.detach(ctx, conn, state, name); err != nil {
			return err
		}
		err = m.remote.DeleteSecret(ctx, conn, name)
		if errors.Is(err, daytona.ErrRemoteConflict) {
			return daytona.ErrModelKeyInUse
		}
	}
	if errors.Is(err, daytona.ErrNotFound) {
		return nil
	}
	return err
}

// detach removes one secret from every sandbox of the ledger in the Daytona
// project, leaving every other attachment as it was, with its variable. A
// sandbox that is gone, or that does not have the secret, is skipped.
func (m *modelKeys) detach(ctx context.Context, conn daytona.Connection, state daytona.State, name string) error {
	for _, record := range state.InProject(conn.ProjectID) {
		if record.DaytonaID == "" {
			continue
		}
		if err := m.detachFrom(ctx, conn, record.DaytonaID, name); err != nil {
			return err
		}
	}
	return nil
}

// detachFrom removes the secret from one sandbox. The change carries the token
// of the read it is based on; when Daytona says that read is stale, the sandbox
// is read once more and the change tried once more.
func (m *modelKeys) detachFrom(ctx context.Context, conn daytona.Connection, id, name string) error {
	for attempt := 0; ; attempt++ {
		attached, err := m.remote.SandboxSecrets(ctx, conn, id)
		if errors.Is(err, daytona.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		kept := slices.DeleteFunc(slices.Clone(attached.Attachments), func(a daytona.SecretAttachment) bool { return a.Name == name })
		if len(kept) == len(attached.Attachments) {
			return nil
		}
		err = m.remote.SetSandboxSecrets(ctx, conn, id, kept, attached.ETag)
		if errors.Is(err, daytona.ErrNotFound) {
			return nil
		}
		if !errors.Is(err, daytona.ErrRemoteStale) || attempt > 0 {
			return err
		}
	}
}

// ours reports whether Daytona has a secret of this name, and answers
// ErrSecretNameTaken when it has one that Remote did not create.
func (m *modelKeys) ours(ctx context.Context, conn daytona.Connection, state daytona.State, name string) (bool, error) {
	description, found, err := m.remote.SecretDescription(ctx, conn, name)
	if err != nil {
		return false, err
	}
	if found && description != daytona.SecretDescription(state.InstanceID) {
		return true, daytona.ErrSecretNameTaken
	}
	return found, nil
}

// forget drops the record of a provider's key for the connection's project.
func (m *modelKeys) forget(ctx context.Context, conn daytona.Connection, provider string) error {
	return m.store.UpdateState(ctx, func(state *daytona.State) error {
		*state = state.WithoutModelKey(conn.ProjectID, provider)
		return nil
	})
}

// current returns the saved connection and the state, after checking with
// Daytona that the key holds the permissions the change needs. The caller
// holds the connection's lock.
func (m *modelKeys) current(ctx context.Context, needed ...string) (daytona.Connection, daytona.State, error) {
	conn, configured, err := m.store.Connection(ctx)
	if err != nil {
		return daytona.Connection{}, daytona.State{}, err
	}
	if !configured {
		return daytona.Connection{}, daytona.State{}, daytona.ErrNotConfigured
	}
	found, err := m.remote.CurrentKey(ctx, conn)
	if err != nil {
		return daytona.Connection{}, daytona.State{}, err
	}
	missing := []string{}
	for _, name := range needed {
		if !slices.Contains(found.Permissions, name) {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return daytona.Connection{}, daytona.State{}, fmt.Errorf("%w: the API key lacks the permissions %s", daytona.ErrInvalid, strings.Join(missing, ", "))
	}
	state, err := m.store.State(ctx)
	if err != nil {
		return daytona.Connection{}, daytona.State{}, err
	}
	return conn, state, nil
}

// plainName turns a refusal because the secret's name is taken into the bare
// sentinel, without Daytona's code.
func plainName(err error) error {
	if errors.Is(err, daytona.ErrSecretNameTaken) {
		return daytona.ErrSecretNameTaken
	}
	return err
}
