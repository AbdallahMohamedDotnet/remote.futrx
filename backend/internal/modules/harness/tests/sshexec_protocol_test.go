package tests

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/rand"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/claude"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/codex"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/runner"
	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
)

// These tests put scripted stand-ins behind the real adapters' protocols,
// through runner.Start and a remote command. They prove the transport carries
// both wire formats intact, in order, with the input half-closed or kept
// open as each protocol needs; they do not prove the real CLIs.

// remoteCollector keeps every update a session reports, without limit.
type remoteCollector struct {
	mu      sync.Mutex
	updates []runner.Update
	changed chan struct{}
}

// remoteNewCollector returns an empty collector.
func remoteNewCollector() *remoteCollector {
	return &remoteCollector{changed: make(chan struct{}, 1)}
}

// record keeps update and wakes anyone waiting.
func (c *remoteCollector) record(update runner.Update) {
	c.mu.Lock()
	c.updates = append(c.updates, update)
	c.mu.Unlock()
	select {
	case c.changed <- struct{}{}:
	default:
	}
}

// snapshot returns the updates kept so far.
func (c *remoteCollector) snapshot() []runner.Update {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]runner.Update(nil), c.updates...)
}

// texts returns the text of every assistant text delta, in order.
func (c *remoteCollector) texts() []string {
	var texts []string
	for _, update := range c.snapshot() {
		if content := update.Event.Content; content != nil && content.Type == service.EventAssistantTextDelta {
			texts = append(texts, content.Text)
		}
	}
	return texts
}

// waitFor polls until check is true on the updates, or fails the test.
func (c *remoteCollector) waitFor(t *testing.T, what string, check func([]runner.Update) bool) {
	t.Helper()
	if !remoteWaitFor(60*time.Second, func() bool { return check(c.snapshot()) }) {
		t.Fatalf("timed out waiting for %s", what)
	}
}

// remoteClaudeLine is the stand-in's text delta line number i.
func remoteClaudeLine(i int, pad string) string {
	return fmt.Sprintf(`[%04d]%s "q" \ é☃`+"\n tail", i, pad)
}

const (
	// remoteClaudeLines lines of remoteClaudePad bytes make more than 5 MB;
	// the stand-in script below writes the same numbers.
	remoteClaudeLines = 130
	remoteClaudePad   = 48000
)

// remoteClaudeScript plays Claude Code in print mode: it reads the whole
// prompt, which the caller half-closes after writing, answers with a digest
// of it, and then streams many large text deltas.
const remoteClaudeScript = `prompt=$(cat)
sum=$(printf %s "$prompt" | sha256sum | cut -d' ' -f1)
printf '{"type":"system","subtype":"init","session_id":"remote-session","model":"m"}\n'
printf '{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"prompt:%s"}}}\n' "$sum"
pad=$(head -c 48000 /dev/zero | tr '\0' 'p')
i=0
while [ $i -lt 130 ]; do
  printf '{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"[%04d]%s \\"q\\" \\\\ é☃\\n tail"}}}\n' $i "$pad"
  i=$((i+1))
done
printf '{"type":"result","subtype":"success","is_error":false,"session_id":"remote-session","model":"m","result":"done","usage":{"input_tokens":1}}\n'
`

// TestRemoteClaudeStreamJSONThroughTheTransport checks the real Claude
// adapter's protocol over a remote command: the prompt, with special
// characters, arrives on stdin before the half-close, and more than 5 MB of
// stream lines come back whole and in order.
func TestRemoteClaudeStreamJSONThroughTheTransport(t *testing.T) {
	remoteServers(t, func(t *testing.T, server *remoteServer) {
		r := server.open(t)
		prompt := "héllo ☃ \"quoted\" 'single' `tick` $(not run) \\ back\nsecond line\ttab " + strings.Repeat("x", 300000)
		digest := sha256.Sum256([]byte(prompt))
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		collector := remoteNewCollector()
		cmd := r.Command(context.WithoutCancel(ctx), harnessruntime.RemoteCommandSpec{Binary: "sh", Arguments: []string{"-c", remoteClaudeScript}})
		session, err := runner.Start(ctx, cmd, claude.Adapter{}, adapter.Run{Request: service.RunRequest{Prompt: prompt}, Message: adapter.TextMessage(prompt)}, collector.record)
		if err != nil {
			t.Fatal(err)
		}
		outcome, err := session.Wait()
		if err != nil || outcome.Result != adapter.ResultCompleted {
			failure, _ := session.Failure()
			t.Fatalf("Wait() = %+v, %v; stderr %q", outcome, err, failure.Stderr)
		}
		texts := collector.texts()
		if len(texts) != remoteClaudeLines+1 {
			t.Fatalf("got %d text deltas, want %d", len(texts), remoteClaudeLines+1)
		}
		if want := "prompt:" + hex.EncodeToString(digest[:]); texts[0] != want {
			t.Fatalf("the prompt arrived changed: %q, want %q", texts[0], want)
		}
		pad := strings.Repeat("p", remoteClaudePad)
		total := 0
		for i := 0; i < remoteClaudeLines; i++ {
			if texts[i+1] != remoteClaudeLine(i, pad) {
				t.Fatalf("delta %d differs or is out of order (%d bytes)", i, len(texts[i+1]))
			}
			total += len(texts[i+1])
		}
		if total < 5<<20 {
			t.Fatalf("only %d bytes were streamed", total)
		}
	})
}

// remoteCodexScript plays the Codex app server: requests and answers are
// interleaved with notifications, one server request (an approval) is asked
// mid-turn and its answer awaited before the turn goes on, and a turn/interrupt
// ends the turn when it comes. MODE is "answer" or "hold".
const remoteCodexScript = `
while IFS= read -r line; do
  case "$line" in
    *'"id":1'*) printf '%s\n' '{"id":1,"result":{}}' ;;
    *'"id":2'*) printf '%s\n' '{"id":2,"result":{"thread":{"id":"thread-1"},"model":"gpt-test"}}' ;;
    *'"id":3'*)
      printf '%s\n' '{"id":3,"result":{"turn":{"id":"turn-1","status":"inProgress","items":[]}}}'
      printf '%s\n' '{"method":"turn/started","params":{"threadId":"thread-1","turn":{"id":"turn-1","status":"inProgress","items":[]}}}'
      printf '%s\n' '{"method":"item/plan/delta","params":{"threadId":"thread-1","turnId":"turn-1","itemId":"plan-1","delta":"before the question "}}'
      if [ "$MODE" = answer ]; then
        printf '%s\n' '{"id":"request-42","method":"item/fileChange/requestApproval","params":{"threadId":"thread-1","turnId":"turn-1","itemId":"item-1"}}'
      else
        sh -c 'sleep '"$MARK"'; :' mark-"$MARK" &
        printf '%s\n' '{"method":"item/plan/delta","params":{"threadId":"thread-1","turnId":"turn-1","itemId":"plan-1","delta":"working "}}'
      fi
      ;;
    *'"request-42"'*'"decision"'*)
      printf '%s\n' '{"method":"item/plan/delta","params":{"threadId":"thread-1","turnId":"turn-1","itemId":"plan-1","delta":"after the answer"}}'
      printf '%s\n' '{"method":"turn/completed","params":{"threadId":"thread-1","turn":{"id":"turn-1","status":"completed","items":[]}}}'
      exit 0
      ;;
    *'"method":"turn/interrupt"'*)
      printf '%s\n' '{"id":4,"result":{}}'
      printf '%s\n' '{"method":"turn/completed","params":{"threadId":"thread-1","turn":{"id":"turn-1","status":"interrupted","items":[]}}}'
      exit 0
      ;;
  esac
done
`

// remoteCodexRun starts the stand-in app server on r behind Codex's real
// protocol with the given mode, and returns the session and what it reports.
func remoteCodexRun(t *testing.T, ctx context.Context, r harnessruntime.RemoteRunner, mode, mark string) (*runner.Session, *remoteCollector) {
	t.Helper()
	collector := remoteNewCollector()
	cmd := r.Command(context.WithoutCancel(ctx), harnessruntime.RemoteCommandSpec{
		Env: []string{"MODE=" + mode, "MARK=" + mark}, Binary: "sh", Arguments: []string{"-c", remoteCodexScript},
	})
	session, err := runner.Start(ctx, cmd, codex.Adapter{}, adapter.Run{
		Request: service.RunRequest{ConversationID: "chat-1", Prompt: "work", Provider: service.ProviderCodex},
		Message: adapter.TextMessage("work"),
	}, collector.record)
	if err != nil {
		t.Fatal(err)
	}
	return session, collector
}

// TestRemoteCodexAppServerThroughTheTransport checks the real Codex
// adapter's JSON-RPC over a remote command: notifications interleave with
// replies, a request from the server mid-turn reaches the caller, the answer
// goes back over the same stdin, and the turn then completes.
func TestRemoteCodexAppServerThroughTheTransport(t *testing.T) {
	remoteServers(t, func(t *testing.T, server *remoteServer) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		session, collector := remoteCodexRun(t, ctx, server.open(t), "answer", "1")
		var request adapter.Interaction
		collector.waitFor(t, "the approval request", func(updates []runner.Update) bool {
			for _, update := range updates {
				if update.Event.Kind == adapter.EventInteractionRequested && update.Event.Interaction != nil {
					request = *update.Event.Interaction
					return true
				}
			}
			return false
		})
		if request.ID != `"request-42"` || request.Method != "item/fileChange/requestApproval" {
			t.Fatalf("interaction = %+v", request)
		}
		if got := strings.Join(collector.texts(), ""); got != "before the question " {
			t.Fatalf("before the answer the run said %q", got)
		}
		if err := session.Send(adapter.Input{Kind: adapter.InputAnswer, Answer: service.InteractionResponse{ID: request.ID, Result: []byte(`{"decision":"decline"}`)}}); err != nil {
			t.Fatalf("Send(answer) = %v", err)
		}
		outcome, err := session.Wait()
		if err != nil || outcome.Result != adapter.ResultCompleted {
			failure, _ := session.Failure()
			t.Fatalf("Wait() = %+v, %v; stderr %q", outcome, err, failure.Stderr)
		}
		if got := strings.Join(collector.texts(), ""); got != "before the question after the answer" {
			t.Fatalf("the run said %q", got)
		}
	})
}

// TestRemoteCodexInterruptEndsTheTurnAndTheRemoteTree checks that cancelling
// a Codex session mid-turn sends the protocol's own interrupt over the
// remote stdin, ends the turn, and leaves no remote process behind.
func TestRemoteCodexInterruptEndsTheTurnAndTheRemoteTree(t *testing.T) {
	remoteServers(t, func(t *testing.T, server *remoteServer) {
		before := remoteFolders()
		mark := strconv.Itoa(4000000 + rand.Intn(5000000))
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		session, collector := remoteCodexRun(t, ctx, server.open(t), "hold", mark)
		collector.waitFor(t, "the turn to be under way", func([]runner.Update) bool {
			return strings.Contains(strings.Join(collector.texts(), ""), "working") && len(remoteProcessesWith(mark)) > 0
		})
		cancel()
		outcome, err := session.Wait()
		if err != nil || outcome.Result != adapter.ResultInterrupted {
			t.Fatalf("Wait() = %+v, %v; want an interrupted turn", outcome, err)
		}
		remoteExpectGone(t, mark, before)
	})
}
