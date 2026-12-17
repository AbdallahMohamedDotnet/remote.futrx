import assert from "node:assert/strict";
import { test } from "vitest";
import { ApiError } from "@/core/errors/apiError.ts";
import { DaytonaChatStarter } from "@/modules/workspace/state/memory/daytonaChatStarter.ts";
import type { ChatMeta } from "@/modules/chat/models/chat.ts";

const chat = (id: string): ChatMeta => ({
  id,
  title: "",
  createdAt: 1,
  lastMessageAt: 1,
});

function setup(
  overrides: {
    removeEmpty?: () => Promise<unknown>;
    create?: () => Promise<ChatMeta>;
  } = {},
) {
  const calls: string[] = [];
  let creates = 0;
  const starter = new DaytonaChatStarter({
    create:
      overrides.create ??
      (async () => {
        creates++;
        calls.push("create");
        return chat("new");
      }),
    moveDraft: (from, to) => calls.push(`move ${from} ${to}`),
    open: (opened) => calls.push(`open ${opened.id}`),
    removeEmpty:
      overrides.removeEmpty ??
      (async () => {
        calls.push("remove");
      }),
  });
  return { calls, starter, creates: () => creates };
}

test("it creates, moves the draft, opens, then removes the chat this tab made", async () => {
  const { calls, starter } = setup();
  starter.markCreated("old");
  await starter.start({ projectId: "p" }, "old");
  assert.deepEqual(calls, ["create", "move old new", "open new", "remove"]);
});

test("a chat this tab did not create is never removed", async () => {
  const { calls, starter } = setup();
  await starter.start({ projectId: "p" }, "old");
  assert.deepEqual(calls, ["create", "move old new", "open new"]);
});

test("a refused removal is silent", async () => {
  const { starter } = setup({
    removeEmpty: async () => {
      throw new ApiError("the chat is not empty", 409);
    },
  });
  starter.markCreated("old");
  const started = await starter.start({ projectId: "p" }, "old");
  assert.equal(started.id, "new");
  await new Promise((resolve) => setTimeout(resolve, 0));
});

test("a failed create touches nothing and can be tried again", async () => {
  let fail = true;
  const { calls, starter } = setup({
    create: async () => {
      calls.push("create");
      if (fail) throw new ApiError("no key", 400);
      return chat("new");
    },
  });
  starter.markCreated("old");
  await assert.rejects(starter.start({}, "old"), /no key/);
  assert.deepEqual(calls, ["create"]);
  fail = false;
  await starter.start({}, "old");
  assert.deepEqual(calls.slice(1), [
    "create",
    "move old new",
    "open new",
    "remove",
  ]);
});

test("a second click while one is under way creates nothing more", async () => {
  const { starter, creates } = setup();
  const first = starter.start({ projectId: "p" }, "old");
  const second = starter.start({ projectId: "p" }, "old");
  assert.equal(await first, await second);
  assert.equal(creates(), 1);
});
