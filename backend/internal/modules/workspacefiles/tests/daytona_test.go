package tests

import (
	"net/http"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	"github.com/futrx-com/remote.futrx.com/internal/modules/workspacefiles"
	"github.com/futrx-com/remote.futrx.com/internal/modules/workspacefiles/transport"
)

func TestDaytonaWorkspaceRoutes(t *testing.T) {
	f := newFixture(t)
	meta := f.chats.metas[projectChat]
	meta.RunLocation = chat.RunLocationDaytona
	f.chats.metas[projectChat] = meta
	f.chats.targetErr = chat.ErrSandboxUpload
	for _, disabled := range []bool{false, true} {
		mux := f.mux(t, f.service(), transport.Config{AuthenticationDisabled: disabled})
		for _, route := range []string{"files/download", "media-open"} {
			got := serve(mux, &member, http.MethodGet, "/api/chats/"+projectChat+"/"+route+"?path=test.png", nil, "")
			if got.Code != http.StatusConflict {
				t.Fatalf("%s: %d %s", route, got.Code, got.Body)
			}
		}
		got := serve(mux, &member, http.MethodPost, workspacefiles.UploadsRoute,
			tusHeader("7", "chatId "+projectChat, "filename a.txt"), "")
		if got.Code != http.StatusConflict || len(f.uploadEntries()) != 0 {
			t.Fatalf("upload: %d %s", got.Code, got.Body)
		}
	}
}
