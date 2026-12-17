package tests

import (
	"context"
	"errors"
	"strings"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/run/service"
)

func TestRemoteTurnsCarryEachPromptActorWithoutHostAccounts(t *testing.T) {
	provider := &accountRecordingProvider{provider: harnessservice.ProviderClaude}
	accounts := &promptAccountCheck{denyAt: 1}
	svc, store, meta := newUsagePromptService(t, provider, &recordingLedger{}, service.WithAccountAccess(accounts))
	_, err := store.Update(context.Background(), meta.ID, func(m *chat.Meta) {
		m.RunLocation = chat.RunLocationDaytona
		m.ProjectID = "project"
		m.AccountID = ""
		m.Cwd = "/host/project"
	})
	if err != nil {
		t.Fatal(err)
	}
	for i, email := range []string{"one@example.com", "two@example.com"} {
		h, err := svc.Start(service.StartInput{ChatID: meta.ID, Prompt: "hello", Actor: service.Actor{Email: email}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if result := <-h.Done; result.Err != nil {
			t.Fatal(result.Err)
		}
		<-h.Done
		req := provider.requests[i]
		if provider.actors[i] != email || !req.Remote || req.ProjectID != "project" || req.AccountID != "" || req.Cwd != "" || len(req.RuntimeEnv) > 0 || len(accounts.ids) != 0 {
			t.Fatal("remote turn lost its actor or used host state")
		}
	}
}

func TestRemoteRewindRetriesInSameChatAsPromptActor(t *testing.T) {
	meta := chat.Meta{ID: "abcdef123456", RunLocation: chat.RunLocationDaytona, SandboxID: "sandbox", ProjectID: "project"}
	rig := newRuntimeRig(t, meta,
		chat.PreparedRun{ResumeID: "gone", NativeCheckpoint: "boundary", NativeConversationID: string(meta.ID), History: harness.History{ThroughSeq: 7}},
		chat.PreparedRun{History: harness.History{Records: []harness.HistoryRecord{{Kind: "user", Text: "retained"}}}},
	)
	if _, result := rig.run(); !errors.Is(result.Err, coreaccess.ErrActorRequired) || len(rig.agent.requests) != 0 {
		t.Fatalf("remote run without a human actor: %v", result.Err)
	}
	email := "human@example.com"
	rig.agent.script = func(ctx context.Context, call int, req harnessservice.RunRequest, emit func(harnessservice.Event)) error {
		actor, ok := coreaccess.ActorFromContext(ctx)
		if !ok || actor.IsSystem() || actor.Email != email || !req.Remote || req.ConversationID != string(meta.ID) || req.ProjectID != "project" {
			return errors.New("remote rewind lost its actor or destination")
		}
		if call == 1 {
			if req.ResumeID != "gone" || !req.Fork || req.NativeCheckpoint != "boundary" {
				return errors.New("missing checkpoint fork")
			}
			return harnessservice.ErrSessionNotFound
		}
		if req.Fork || req.ResumeID != "" || req.NativeCheckpoint != "" || !strings.Contains(req.Prompt, "retained") {
			return errors.New("failed to recover retained history")
		}
		return completes(ctx, call, req, emit)
	}
	svc := service.New(rig.chats, nil, nil, rig.registry)
	handle, err := svc.Start(service.StartInput{ChatID: meta.ID, Prompt: "continue", Actor: service.Actor{Email: email}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result := awaitIdle(t, handle); result.Err != nil || len(rig.agent.requests) != 2 {
		t.Fatalf("rewind result %v, calls %d", result.Err, len(rig.agent.requests))
	}
	got, err := rig.chats.Get(context.Background(), meta.ID)
	if err != nil || got.RunLocation != meta.RunLocation || got.SandboxID != meta.SandboxID {
		t.Fatal("recovery changed the chat location")
	}
}
