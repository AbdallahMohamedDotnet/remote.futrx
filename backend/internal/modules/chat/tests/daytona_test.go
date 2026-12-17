package tests

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat/transport"
	runservice "github.com/futrx-com/remote.futrx.com/internal/modules/run/service"
)

// sandboxPort returns a server-selected source and fails any account lookup.
type sandboxPort struct {
	t      *testing.T
	source chat.Repository
}

// Authorize accepts only the expected project and provider.
func (p sandboxPort) Authorize(_ context.Context, id chat.ProjectID, provider chat.Provider) (chat.Repository, error) {
	if id != "p1" || provider != chat.ProviderCodex {
		return chat.Repository{}, chat.ErrSandboxForbidden
	}
	return p.source, nil
}

// Resolve fails the test if a sandbox chat tries to use local credentials.
func (p sandboxPort) Resolve(context.Context, chat.Provider, string) (string, error) {
	p.t.Fatal("unexpected account lookup")
	return "", nil
}

// TestDaytonaChat exercises the HTTP boundary and the persisted first-turn binding.
func TestDaytonaChat(t *testing.T) {
	ctx := context.Background()
	f := newChatRoutesFixture(t)
	port := sandboxPort{t, chat.Repository{Origin: "https://example.org/repo", Branch: "main", Commit: strings.Repeat("a", 40)}}
	chats := service.New(f.store, f.projects, nil, service.WithBranchRewinder(f.store), service.WithAuthorizer(f.permissions), service.WithAccountAccess(port))
	f.serve(chats, transport.Config{})
	request := func(method, path, body string, status int) string {
		t.Helper()
		r := f.do(t, chatRoutesAdmin, method, path, body)
		if r.Code != status {
			t.Fatalf("%s %s: %d %s", method, path, r.Code, r.Body)
		}
		return r.Body.String()
	}
	body := `{"projectId":"p1","runLocation":"daytona","provider":"codex","sandboxId":"fake","repository":{"origin":"fake"}}`
	request("POST", chat.CollectionRoute, body, 503)
	service.WithSandboxChats(port)(chats)
	for _, bad := range []string{`{"runLocation":"other"}`, `{"projectId":"p1","runLocation":"daytona","accountId":""}`, `{"projectId":"p1","runLocation":"daytona","cwd":null}`, `{"runLocation":"daytona"}`, `{"runLocation":"daytona","projectId":"p1","cwd":"/"}`, `{"runLocation":"daytona","projectId":"p1","selectedSkills":[]}`, `{"runLocation":"daytona","projectId":"p1","accountId":"a"}`} {
		request("POST", chat.CollectionRoute, bad, 400)
	}
	request("POST", chat.CollectionRoute, strings.Replace(body, "codex", "kimi", 1), 403)
	created := request("POST", chat.CollectionRoute, body, 201)
	var m chat.Meta
	if err := json.Unmarshal([]byte(created), &m); err != nil || m.SandboxID != "" || m.Cwd != "" || strings.Contains(created, "repository") {
		t.Fatal(created)
	}
	path := chat.ResourceRoute + string(m.ID)
	bound := make(chan error, 2)
	for _, id := range []string{"one", "two"} {
		go func() { bound <- chats.BindSandbox(ctx, m.ID, id) }()
	}
	a, b := <-bound, <-bound
	if !(a == nil && errors.Is(b, chat.ErrSandboxBinding) || b == nil && errors.Is(a, chat.ErrSandboxBinding)) {
		t.Fatal(a, b)
	}
	before, err := chats.Get(ctx, m.ID)
	if err != nil || before.SandboxID == "" || before.Repository == nil || *before.Repository != port.source {
		t.Fatal(before, err)
	}
	if err := chats.BindSandbox(ctx, m.ID, before.SandboxID); err != nil {
		t.Fatal(err)
	}
	request("PATCH", path, `{"runLocation":"","sandboxId":"fake","repository":{"origin":"fake"},"model":"new","provider":"codex","mode":"plan"}`, 200)
	for _, bad := range []string{`{"provider":"claude"}`, `{"accountId":"other"}`, `{"cwd":""}`, `{"selectedSkills":[{}]}`} {
		request("PATCH", path, bad, 409)
	}
	request("POST", path+"/fork", "", 409)
	if _, err := chats.UploadTarget(ctx, m.ID); !errors.Is(err, chat.ErrSandboxUpload) {
		t.Fatal(err)
	}
	for i, event := range []chat.Event{{Type: "system", Subtype: "daytona_setup"}, {Type: "user", Text: "test"}} {
		event.T = int64(100 + i)
		if _, err := f.store.AppendEvent(ctx, m.ID, event); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := chats.Rewind(ctx, m.ID, 101); err != nil {
		t.Fatal(err)
	}
	if events, err := chats.Events(ctx, m.ID); err != nil || len(events) != 0 {
		t.Fatal(events, err)
	}
	after, err := chats.Get(ctx, m.ID)
	if err != nil || after.Model != "new" || after.RunLocation != "daytona" || after.SandboxID != before.SandboxID || after.Repository == nil || *after.Repository != port.source {
		t.Fatal(after, err)
	}
	request("DELETE", path+"?onlyIfEmpty=true", "", 409)
	request("DELETE", path, "", 200)
}

// TestDeleteIfEmpty checks retained branches and races admission through the real hub.
func TestDeleteIfEmpty(t *testing.T) {
	ctx := context.Background()
	f := newChatRoutesFixture(t)
	hub := runservice.NewHub(f.store)
	chats := service.New(f.store, f.projects, hub, service.WithAuthorizer(f.permissions), service.WithBranchForker(f.store))
	f.serve(chats, transport.Config{})
	create := func() chat.ID {
		m, err := chats.Create(adminContext(), service.CreateInput{})
		if err != nil {
			t.Fatal(err)
		}
		return m.ID
	}
	id := create()
	remove := func(query string, want int) {
		t.Helper()
		r := f.do(t, chatRoutesAdmin, "DELETE", chat.ResourceRoute+string(id)+query, "")
		if r.Code != want {
			t.Fatal(query, r.Code, r.Body.String())
		}
	}
	for _, query := range []string{"?onlyIfEmpty=false", "?onlyIfEmpty", "?onlyIfEmpty=true&onlyIfEmpty=false", "?onlyIfEmpty=%xx"} {
		remove(query, 400)
	}
	run, _ := hub.StartRun(id, func() {})
	remove("?onlyIfEmpty=true", 409)
	hub.FinishRun(id, run)
	child, err := chats.Fork(adminContext(), id)
	if err != nil {
		t.Fatal(err)
	}
	remove("?onlyIfEmpty=true", 409)
	if err := chats.Delete(ctx, child.ID); err != nil {
		t.Fatal(err)
	}
	remove("?onlyIfEmpty=true", 200)
	for range 20 {
		target := create()
		started := make(chan uint64)
		go func() { run, _ := hub.StartRun(target, func() {}); started <- run }()
		err := chats.DeleteIfEmpty(ctx, target)
		run := <-started
		_, lookup := chats.Get(ctx, target)
		hub.FinishRun(target, run)
		if !(err == nil && errors.Is(lookup, chat.ErrNotFound) || errors.Is(err, chat.ErrChatNotEmpty) && lookup == nil) {
			t.Fatal(err, lookup)
		}
	}
}

// TestDaytonaReopen verifies private metadata survives a database restart.
func TestDaytonaReopen(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := service.OpenDatabase(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	source := chat.Repository{Origin: "https://example.org/repo", Commit: strings.Repeat("b", 40)}
	meta, err := db.Create(ctx, chat.Meta{RunLocation: chat.RunLocationDaytona, Repository: &source, SandboxID: "bound"})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = service.OpenDatabase(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	got, err := db.Get(ctx, meta.ID)
	if err != nil || got.RunLocation != chat.RunLocationDaytona || got.SandboxID != "bound" || got.Repository == nil || *got.Repository != source {
		t.Fatal(got, err)
	}
}
