package tests

import (
	"fmt"
	"net/url"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
)

// pages reads a whole list a few at a time and returns the sandboxes in
// order, failing on a repeated one.
func pages(t *testing.T, e *env, user, scope string, size int) []daytona.Sandbox {
	t.Helper()
	var all []daytona.Sandbox
	seen := map[string]bool{}
	cursor := ""
	for round := 0; round < 50; round++ {
		query := url.Values{"scope": {scope}, "limit": {fmt.Sprint(size)}}
		if cursor != "" {
			query.Set("cursor", cursor)
		}
		var page daytona.SandboxPage
		e.call(user, "GET", daytona.SandboxesRoute+"?"+query.Encode(), nil).want(t, 200).into(t, &page)
		for _, sandbox := range page.Sandboxes {
			if seen[sandbox.ID] {
				t.Fatalf("%s appears twice", sandbox.ID)
			}
			seen[sandbox.ID] = true
			all = append(all, sandbox)
		}
		if page.NextCursor == "" {
			return all
		}
		cursor = page.NextCursor
	}
	t.Fatal("the list never ended")
	return nil
}

// Both scopes list every sandbox exactly once across pages, and a user's own
// come newest first.
func TestPagination(t *testing.T) {
	e := newEnv(t, withLimits(func(l *daytona.Limits) { l.MaxSandboxesPerUser = 20 }))
	for i := 0; i < 7; i++ {
		if i%2 == 0 {
			e.clock.advance(time.Second)
		}
		e.made(alice, fmt.Sprintf("page-%d", i))
	}
	mine := pages(t, e, alice, daytona.ScopeMine, 3)
	if len(mine) != 7 {
		t.Fatalf("mine = %d sandboxes, want 7", len(mine))
	}
	for i := 1; i < len(mine); i++ {
		if mine[i].CreatedAt > mine[i-1].CreatedAt {
			t.Fatalf("not newest first at %d: %d after %d", i, mine[i].CreatedAt, mine[i-1].CreatedAt)
		}
	}
	if all := pages(t, e, viewer, daytona.ScopeAll, 2); len(all) != 7 {
		t.Fatalf("all = %d sandboxes, want 7", len(all))
	}
}

// A bad cursor, limit, or scope is a bad request.
func TestListRejectsBadQueries(t *testing.T) {
	e := newEnv(t)
	for _, query := range []string{"cursor=!!!", "cursor=" + url.QueryEscape("bm90LWEtY3Vyc29y"), "limit=0x", "limit=-1", "limit=101", "limit=abc", "scope=everyone"} {
		e.call(alice, "GET", daytona.SandboxesRoute+"?"+query, nil).want(t, 400)
	}
	e.call(alice, "GET", daytona.SandboxesRoute+"?limit=100", nil).want(t, 200)
}

// A sandbox deleted in Daytona disappears from its owner's list and is
// dropped; one the search does not show yet stays.
func TestListReadsEachSandboxLive(t *testing.T) {
	e := newEnv(t, withLimits(func(l *daytona.Limits) { l.MaxSandboxesPerUser = 5 }))
	gone := e.made(alice, "gone")
	e.fake.SetStaleSearch(true)
	lagging := e.made(alice, "lagging")
	e.fake.Remove(gone.ID)

	listed := pages(t, e, alice, daytona.ScopeMine, 10)
	if len(listed) != 1 || listed[0].ID != lagging.ID {
		t.Fatalf("list = %+v, want only the lagging sandbox", listed)
	}
	if records := e.records(); len(records) != 1 || records[0].DaytonaID != lagging.ID {
		t.Fatalf("records = %+v, want the vanished one dropped and the lagging one kept", records)
	}
}
