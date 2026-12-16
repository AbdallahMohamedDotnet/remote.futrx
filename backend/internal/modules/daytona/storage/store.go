// Package storage keeps the Daytona module's files: the connection, with its
// key, in connection.json, and the installation's identity, limits, and
// sandbox ledger in state.json. Both are private to the server (mode 0600).
package storage

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
)

// Store keeps the module's two files. Each is replaced whole through a
// temporary file, and each has its own lock.
type Store struct {
	dir          string
	connectionMu sync.Mutex
	stateMu      sync.Mutex
}

// connectionRecord is the private on-disk shape of the connection.
type connectionRecord struct {
	APIURL    string `json:"apiUrl"`
	APIKey    string `json:"apiKey"`
	ProjectID string `json:"projectId"`
	CheckedAt int64  `json:"checkedAt"`
}

// New opens the module's folder under dataDir, creating it when needed.
func New(dataDir string) (*Store, error) {
	dir := filepath.Join(dataDir, daytona.DataDirectory)
	if err := os.MkdirAll(dir, corestorage.DirMode); err != nil {
		return nil, fmt.Errorf("create daytona folder: %w", err)
	}
	if err := os.Chmod(dir, corestorage.DirMode); err != nil {
		return nil, fmt.Errorf("protect daytona folder: %w", err)
	}
	return &Store{dir: dir}, nil
}

// Connection returns the saved connection, or false when none is saved.
func (s *Store) Connection(ctx context.Context) (daytona.Connection, bool, error) {
	if err := ctx.Err(); err != nil {
		return daytona.Connection{}, false, err
	}
	s.connectionMu.Lock()
	defer s.connectionMu.Unlock()

	raw, err := os.ReadFile(s.path(daytona.ConnectionFile))
	if errors.Is(err, os.ErrNotExist) {
		return daytona.Connection{}, false, nil
	}
	if err != nil {
		return daytona.Connection{}, false, err
	}
	var record connectionRecord
	if err := json.Unmarshal(raw, &record); err != nil {
		return daytona.Connection{}, false, errors.New("the saved Daytona connection is unreadable")
	}
	return daytona.Connection{
		APIURL:    record.APIURL,
		APIKey:    daytona.Secret(record.APIKey),
		ProjectID: record.ProjectID,
		CheckedAt: record.CheckedAt,
	}, true, nil
}

// SaveConnection replaces the saved connection.
func (s *Store) SaveConnection(ctx context.Context, conn daytona.Connection) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.connectionMu.Lock()
	defer s.connectionMu.Unlock()
	return s.write(daytona.ConnectionFile, connectionRecord{
		APIURL:    conn.APIURL,
		APIKey:    conn.APIKey.Reveal(),
		ProjectID: conn.ProjectID,
		CheckedAt: conn.CheckedAt,
	})
}

// DeleteConnection forgets the saved connection. It is not an error when none
// is saved.
func (s *Store) DeleteConnection(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.connectionMu.Lock()
	defer s.connectionMu.Unlock()
	if err := os.Remove(s.path(daytona.ConnectionFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return corestorage.SyncDir(s.dir)
}

// State returns a copy of the installation's state. The first call creates
// it, with a new identity and the default limits.
func (s *Store) State(ctx context.Context) (daytona.State, error) {
	if err := ctx.Err(); err != nil {
		return daytona.State{}, err
	}
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	return s.loadLocked()
}

// UpdateState applies change to a copy of the state and saves the result,
// holding one lock from the read to the write. When change returns an error
// nothing is saved and the error is returned.
func (s *Store) UpdateState(ctx context.Context, change func(*daytona.State) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	state, err := s.loadLocked()
	if err != nil {
		return err
	}
	if err := change(&state); err != nil {
		return err
	}
	return s.write(daytona.StateFile, state.Clone())
}

// loadLocked reads the state, creating and saving it when the file is absent.
// A file that cannot be read as a valid state is an error, never a reset. The
// caller holds stateMu.
func (s *Store) loadLocked() (daytona.State, error) {
	raw, err := os.ReadFile(s.path(daytona.StateFile))
	if errors.Is(err, os.ErrNotExist) {
		return s.createLocked()
	}
	if err != nil {
		return daytona.State{}, err
	}
	var state daytona.State
	if err := json.Unmarshal(raw, &state); err != nil {
		return daytona.State{}, errors.New("the Daytona state file is unreadable")
	}
	if state.Version != daytona.StateVersion || state.InstanceID == "" || len(state.OwnerSalt) != daytona.OwnerSaltBytes {
		return daytona.State{}, errors.New("the Daytona state file is not valid")
	}
	limits, err := state.Limits.Checked()
	if err != nil {
		return daytona.State{}, errors.New("the Daytona state file holds invalid limits")
	}
	state.Limits = limits
	if state.Records == nil {
		state.Records = []daytona.Record{}
	}
	return state.Clone(), nil
}

// createLocked writes the first state. The caller holds stateMu.
func (s *Store) createLocked() (daytona.State, error) {
	id := make([]byte, 16)
	salt := make([]byte, daytona.OwnerSaltBytes)
	if _, err := rand.Read(id); err != nil {
		return daytona.State{}, err
	}
	if _, err := rand.Read(salt); err != nil {
		return daytona.State{}, err
	}
	state := daytona.State{
		Version:    daytona.StateVersion,
		InstanceID: hex.EncodeToString(id),
		OwnerSalt:  salt,
		Limits:     daytona.DefaultLimits(),
		Records:    []daytona.Record{},
		ModelKeys:  []daytona.ModelKey{},
		HostKeys:   []daytona.HostKey{},
	}
	if err := s.write(daytona.StateFile, state); err != nil {
		return daytona.State{}, err
	}
	return state.Clone(), nil
}

// path returns where one of the module's files lives.
func (s *Store) path(name string) string {
	return filepath.Join(s.dir, name)
}

// write replaces a file with value as JSON, then flushes the folder.
func (s *Store) write(name string, value any) error {
	err := corestorage.ReplaceFileWith(s.path(name), corestorage.FileMode, func(w io.Writer) error {
		encoder := json.NewEncoder(w)
		encoder.SetIndent("", "  ")
		return encoder.Encode(value)
	})
	if err != nil {
		return err
	}
	return corestorage.SyncDir(s.dir)
}
