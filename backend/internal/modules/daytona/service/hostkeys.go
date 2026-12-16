package service

import (
	"context"
	"strconv"
	"sync"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
)

// hostKeys reads the SSH host keys of the gateways Daytona names and records
// what an administrator confirms. A key is trusted only after an
// administrator confirmed it: reading a key records it as seen and never as
// confirmed.
type hostKeys struct {
	store  Store
	remote Remote
	reader HostKeyReader
	now    func() time.Time
	// mu guards lastLook.
	mu sync.Mutex
	// lastLook is when a plain look at the connection last read the gateway.
	lastLook time.Time
}

// observe reads the key the server presents and records it as seen, creating
// the entry for the gateway when there is none. It never confirms a key.
func (h *hostKeys) observe(ctx context.Context, conn daytona.Connection, host string, port int) error {
	state, err := h.store.State(ctx)
	if err != nil {
		return err
	}
	known, found := state.HostKey(conn.APIURL, host, port)
	live, err := h.read(ctx, known, host, port)
	if err != nil || (found && known.Seen == live) {
		return err
	}
	return h.store.UpdateState(ctx, func(state *daytona.State) error {
		*state = state.WithSeenHostKey(conn.APIURL, host, port, live, h.now().UnixMilli())
		return nil
	})
}

// refresh finds the gateway Daytona names and observes it. A failure keeps
// what is stored and is not reported: it must never fail what asked for the
// refresh. The work is bounded to a few seconds.
func (h *hostKeys) refresh(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, daytona.HostKeyTimeout)
	defer cancel()
	conn, configured, err := h.store.Connection(ctx)
	if err != nil || !configured {
		return
	}
	host, port, err := h.remote.SSHGateway(ctx, conn)
	if err != nil || !daytona.ValidHost(host) || !daytona.ValidPort(port) {
		return
	}
	_ = h.observe(ctx, conn, host, port)
}

// refreshIfDue refreshes unless a plain look did so within the last minute.
func (h *hostKeys) refreshIfDue(ctx context.Context) {
	h.mu.Lock()
	now := h.now()
	due := now.Sub(h.lastLook) >= daytona.HostKeyRefreshWait
	if due {
		h.lastLook = now
	}
	h.mu.Unlock()
	if due {
		h.refresh(ctx)
	}
}

// confirm reads the gateway's key again, live, records it as seen, and
// confirms it only when its fingerprint is the one the administrator was
// shown. Only a gateway Daytona named, and so already in the state for the
// connection's address, is ever dialled.
func (h *hostKeys) confirm(ctx context.Context, request daytona.HostKeyConfirmation) (daytona.HostKeyInfo, error) {
	conn, configured, err := h.store.Connection(ctx)
	if err != nil {
		return daytona.HostKeyInfo{}, err
	}
	if !configured {
		return daytona.HostKeyInfo{}, daytona.ErrNotConfigured
	}
	state, err := h.store.State(ctx)
	if err != nil {
		return daytona.HostKeyInfo{}, err
	}
	known, found := state.HostKey(conn.APIURL, request.Host, request.Port)
	if !found {
		return daytona.HostKeyInfo{}, daytona.ErrNotFound
	}
	readCtx, cancel := context.WithTimeout(ctx, daytona.HostKeyTimeout)
	defer cancel()
	live, err := h.read(readCtx, known, request.Host, request.Port)
	if err != nil {
		return daytona.HostKeyInfo{}, err
	}
	shown := daytona.Fingerprint(live) == request.Fingerprint
	var info daytona.HostKeyInfo
	err = h.store.UpdateState(ctx, func(state *daytona.State) error {
		at := h.now().UnixMilli()
		*state = state.WithSeenHostKey(conn.APIURL, request.Host, request.Port, live, at)
		if shown {
			*state = state.WithConfirmedHostKey(conn.APIURL, request.Host, request.Port, at)
		}
		current, _ := state.HostKey(conn.APIURL, request.Host, request.Port)
		info = current.Info()
		return nil
	})
	if err != nil {
		return daytona.HostKeyInfo{}, err
	}
	if !shown {
		return daytona.HostKeyInfo{}, daytona.ErrHostKeyMismatch
	}
	return info, nil
}

// read asks the server for its host key, preferring the type already known
// for it, and answers ErrHostUnreachable when it cannot be read.
func (h *hostKeys) read(ctx context.Context, known daytona.HostKey, host string, port int) (string, error) {
	if h.reader == nil {
		return "", daytona.ErrHostUnreachable
	}
	prefer := daytona.KeyType(known.Confirmed)
	if prefer == "" {
		prefer = daytona.KeyType(known.Seen)
	}
	key, err := h.reader.HostKey(ctx, host, strconv.Itoa(port), prefer)
	if err != nil || daytona.Fingerprint(key) == "" {
		return "", daytona.ErrHostUnreachable
	}
	return key, nil
}
