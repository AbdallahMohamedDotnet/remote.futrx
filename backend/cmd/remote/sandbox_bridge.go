package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/modules/chat/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
	daytonaservice "github.com/futrx-com/remote.futrx.com/internal/modules/daytona/service"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
)

// sandboxBridge connects the chat record and the agent launcher to the same
// execution policy. Composition fills both services before accepting requests.
type sandboxBridge struct {
	chats   *chatservice.Service
	daytona *daytonaservice.Service
}

// Authorize captures the repository once, independently of later host edits.
func (b *sandboxBridge) Authorize(ctx context.Context, p chat.ProjectID, provider chat.Provider) (chat.Repository, error) {
	actor, ok := coreaccess.ActorFromContext(ctx)
	if !ok || actor.IsSystem() {
		return chat.Repository{}, chat.ErrSandboxForbidden
	}
	repo, err := b.daytona.AuthorizeChat(ctx, coreaccess.Caller{Email: actor.Email}, string(p), string(provider))
	switch {
	case err == nil:
		return chat.Repository{Origin: repo.Origin, Branch: repo.Branch, Commit: repo.Commit}, nil
	case errors.Is(err, daytona.ErrForbidden), errors.Is(err, daytona.ErrNotFound):
		return chat.Repository{}, chat.ErrSandboxForbidden
	case errors.Is(err, daytona.ErrInvalid):
		return chat.Repository{}, fmt.Errorf("%w %s", chat.ErrSandboxInvalid, err)
	case errors.Is(err, daytona.ErrHostKeyMismatch):
		return chat.Repository{}, fmt.Errorf("%w Confirm the Daytona SSH gateway key.", chat.ErrSandboxConflict)
	default:
		return chat.Repository{}, chat.ErrSandboxUnavailable
	}
}

// RemoteHost resolves the recorded chat, never an ID supplied by the browser.
func (b *sandboxBridge) RemoteHost(ctx context.Context, r harnessservice.ProjectPreparationRequest) (*harnessservice.RemoteHost, error) {
	if !r.Remote {
		return nil, nil
	}
	id := chat.ID(r.ConversationID)
	meta, err := b.chats.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if meta.RunLocation != chat.RunLocationDaytona || meta.Repository == nil || string(meta.ProjectID) != string(r.ProjectID) || r.CLI.Binary != string(meta.Provider) {
		return nil, chat.ErrSandboxBinding
	}
	source := meta.Repository
	lease, release := context.WithCancel(ctx)
	target, err := b.daytona.PrepareTurn(lease, daytonaservice.Turn{
		ProjectID: string(meta.ProjectID), ChatID: string(id), SandboxID: meta.SandboxID,
		Setup: daytona.AgentSetup{Origin: source.Origin, Branch: source.Branch, Commit: source.Commit, Version: r.CLI.Version, Provider: string(meta.Provider), SessionID: meta.SessionID(meta.Provider)},
		Bind:  func(ctx context.Context, sandbox string) error { return b.chats.BindSandbox(ctx, id, sandbox) },
		Report: func(step, sandbox string) {
			if r.Emit == nil {
				return
			}
			data, _ := json.Marshal(map[string]string{"step": step, "sandboxId": sandbox})
			r.Emit(harnessservice.Event{Type: harnessservice.EventSystem, Subtype: "daytona_setup", Provider: meta.Provider, ConversationID: string(id), Data: data})
		},
	})
	if err != nil {
		release()
		return nil, fmt.Errorf("Daytona could not prepare this chat: %w", err)
	}
	return &harnessservice.RemoteHost{Address: target.Host, Port: target.Port, User: target.User.Reveal(), HostKeys: []string{target.HostKey}, Workspace: target.Workspace, UserHome: target.Home, SendSecrets: target.SendSecrets, Release: release}, nil
}
