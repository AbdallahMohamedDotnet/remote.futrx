package main

import (
	"context"
	"errors"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/modules/chat/service"
	chatstorage "github.com/futrx-com/remote.futrx.com/internal/modules/chat/storage"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
	daytonaservice "github.com/futrx-com/remote.futrx.com/internal/modules/daytona/service"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
)

// TestSandboxBridgeRequiresStoredTarget verifies the launch boundary against
// a persisted chat and an unauthenticated turn. Only local turns may fall back.
func TestSandboxBridgeRequiresStoredTarget(t *testing.T) {
	ctx := context.Background()
	store, err := chatstorage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	bridge := sandboxBridge{chats: chatservice.New(store, nil, nil), daytona: &daytonaservice.Service{}}
	meta := chat.Meta{
		ID: "abcd", ProjectID: "1234", Provider: "codex", RunLocation: chat.RunLocationDaytona,
		Repository: &chat.Repository{Origin: "https://example.org/demo", Commit: "abc"},
	}
	if _, err := store.Create(ctx, meta); err != nil {
		t.Fatal(err)
	}
	if err := bridge.chats.BindSandbox(ctx, meta.ID, "box"); err != nil {
		t.Fatal(err)
	}
	req := harnessservice.ProjectPreparationRequest{ConversationID: string(meta.ID), ProjectID: "1234"}
	if host, err := bridge.RemoteHost(ctx, req); host != nil || err != nil {
		t.Fatal("local run was redirected")
	}
	req.Remote = true
	req.CLI.Binary = "claude"
	check := func(want error) {
		t.Helper()
		if host, err := bridge.RemoteHost(ctx, req); host != nil || !errors.Is(err, want) {
			t.Fatalf("expected %v, got %v", want, err)
		}
	}
	check(chat.ErrSandboxBinding)
	req.CLI.Binary = "codex"
	req.ProjectID = "5678"
	check(chat.ErrSandboxBinding)
	req.ProjectID = "1234"
	check(daytona.ErrForbidden)
}
