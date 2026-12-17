import assert from "node:assert/strict";
import { test } from "vitest";
import type { ChatMessageBlock } from "@/modules/chat/models/chatMessage.ts";
import {
  hasVisibleAssistantContent,
  promptTimeBefore,
  showTerminalTurnStatus,
  showTurnActivity,
} from "@/modules/chat/services/turnVisibility.ts";

const completed: ChatMessageBlock = {
  type: "assistant",
  parts: [],
  t: 1,
  isComplete: true,
};
const running: ChatMessageBlock = {
  type: "assistant",
  parts: [{ kind: "turn-status", status: "inProgress" }],
  t: 2,
  isComplete: false,
};

test("shows turn activity immediately after a local send, before the server echoes it", () => {
  assert.equal(showTurnActivity("streaming", [completed], true), true);
  assert.equal(
    showTurnActivity(
      "streaming",
      [completed, { type: "user", text: "hi", t: 2 }],
      false,
    ),
    true,
  );
  assert.equal(
    showTurnActivity("streaming", [completed, running], false),
    true,
  );
});

test("stops activity when the turn ends or a visible thinking part takes over", () => {
  assert.equal(showTurnActivity("streaming", [completed], false), false);
  assert.equal(showTurnActivity("ready", [running], true), false);
  assert.equal(
    showTurnActivity(
      "streaming",
      [{ ...running, parts: [{ kind: "thinking", text: "reasoning" }] }],
      false,
    ),
    false,
  );
  assert.equal(
    showTurnActivity(
      "streaming",
      [{ type: "error", message: "failed", t: 3 }],
      false,
    ),
    false,
  );
});

test("shows a live handoff after reconnect even if the transcript ends on a completed turn", () => {
  const handoff = { from: "codex", to: "claude" };
  assert.equal(
    showTurnActivity("streaming", [completed], false, handoff),
    true,
  );
  assert.equal(showTurnActivity("ready", [completed], false, handoff), false);
  assert.equal(showTurnActivity("streaming", [completed], false, null), false);
});

test("hides routine and interrupted provider status rows while retaining failures", () => {
  assert.equal(hasVisibleAssistantContent(running), false);
  assert.equal(showTerminalTurnStatus("completed"), false);
  assert.equal(showTerminalTurnStatus("interrupted"), false);
  assert.equal(showTerminalTurnStatus("failed"), true);
  assert.equal(
    hasVisibleAssistantContent({
      ...running,
      parts: [{ kind: "turn-status", status: "interrupted" }],
    }),
    false,
  );
  assert.equal(
    hasVisibleAssistantContent({
      ...running,
      parts: [{ kind: "turn-status", status: "failed" }],
    }),
    true,
  );
});

test("the run card waits for the sandbox, then shows before the first output", () => {
  const step = (s: string) => ({ step: s as "creating" | "ready" });
  const prompt = { type: "user" as const, text: "go", t: 1 };
  const preparing = { type: "setup" as const, steps: [step("creating")], t: 2 };
  const ready = {
    type: "setup" as const,
    steps: [step("creating"), step("ready")],
    t: 2,
  };
  assert.equal(
    showTurnActivity("streaming", [prompt, preparing], false),
    false,
  );
  assert.equal(showTurnActivity("streaming", [prompt, ready], false), true);
});

test("a turn is timed from the prompt, past a setup block", () => {
  const prompt = { type: "user" as const, text: "go", t: 10 };
  const setup = { type: "setup" as const, steps: [], t: 11 };
  const answer = {
    type: "assistant" as const,
    parts: [],
    t: 12,
    isComplete: false,
  };
  assert.equal(promptTimeBefore([prompt, setup, answer], 2), 10);
  assert.equal(promptTimeBefore([prompt, answer], 1), 10);
  assert.equal(promptTimeBefore([setup, answer], 1), undefined);
});
