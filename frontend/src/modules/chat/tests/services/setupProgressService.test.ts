import assert from "node:assert/strict";
import { test } from "vitest";
import type { ChatEvent } from "@/modules/chat/models/chat.ts";
import type { SetupBlock } from "@/modules/chat/models/chatMessage.ts";
import { chatEventStateProjector } from "@/modules/chat/services/chatEventStateProjector.ts";
import { setupProgressService as service } from "@/modules/chat/services/setupProgressService.ts";

const setup = (
  step: string,
  t: number,
  extra: Record<string, unknown> = {},
): ChatEvent => ({
  type: "system",
  subtype: "daytona_setup",
  t,
  seq: t,
  data: { step, ...extra },
});
const user: ChatEvent = { type: "user", text: "go", t: 1, seq: 1 };
const project = (events: ChatEvent[]) =>
  chatEventStateProjector.fromEvents(events, { hasMore: false }).blocks;
const setupBlock = (blocks: ReturnType<typeof project>) =>
  blocks.find((block): block is SetupBlock => block.type === "setup");

test("consecutive setup events become one block after the prompt", () => {
  const blocks = project([
    user,
    setup("creating", 2),
    setup("starting", 3, { sandboxId: "sb-1" }),
    setup("cloning", 4, { detail: "Cloning the project." }),
  ]);
  assert.deepEqual(
    blocks.map((block) => block.type),
    ["user", "setup"],
  );
  const block = setupBlock(blocks);
  assert.deepEqual(
    block?.steps.map((entry) => entry.step),
    ["creating", "starting", "cloning"],
  );
  assert.equal(block?.steps[2].detail, "Cloning the project.");
  assert.equal(block?.sandboxId, "sb-1");
});

test("an unknown step is skipped and an event for the same step updates it", () => {
  const blocks = project([
    user,
    setup("creating", 2),
    setup("teleporting", 3),
    setup("constructor", 3),
    setup("creating", 4, { detail: "Still creating." }),
  ]);
  const block = setupBlock(blocks);
  assert.equal(block?.steps.length, 1);
  assert.equal(block?.steps[0].detail, "Still creating.");
  assert.deepEqual(project([user, setup("teleporting", 2)]).length, 1);
});

test("appending live gives the same blocks as reading the history", () => {
  const events = [
    user,
    setup("creating", 2),
    setup("ready", 3),
    {
      type: "assistant_text",
      text: "hi",
      t: 4,
      seq: 4,
    } as ChatEvent,
  ];
  let state = chatEventStateProjector.fromEvents(events.slice(0, 1), {
    hasMore: false,
  });
  for (const event of events.slice(1))
    state = chatEventStateProjector.append(state, [event]);
  assert.deepEqual(state.blocks, project(events));
  assert.deepEqual(
    project(events).map((block) => block.type),
    ["user", "setup", "assistant"],
  );
});

test("a block across a page boundary is the same as one read whole", () => {
  const events = [
    user,
    setup("creating", 2),
    setup("starting", 3),
    setup("ready", 4),
  ];
  let state = chatEventStateProjector.fromEvents(events.slice(2), {
    hasMore: true,
    nextBefore: 2,
  });
  state = chatEventStateProjector.prepend(state, {
    events: events.slice(0, 2),
    lastSeq: 4,
    hasMore: false,
  });
  assert.deepEqual(state.blocks, project(events));
});

test("after ready a new setup event starts a new block", () => {
  const blocks = project([
    user,
    setup("ready", 2),
    { type: "complete", t: 3, seq: 3 } as ChatEvent,
    { type: "user", text: "again", t: 4, seq: 4 },
    setup("resuming", 5),
  ]);
  assert.equal(blocks.filter((block) => block.type === "setup").length, 2);
});

test("only the newest block of a running run spins; otherwise it shows as stopped", () => {
  const block = setupBlock(
    project([user, setup("creating", 2), setup("cloning", 3)]),
  )!;
  const running = service.view(block, true);
  assert.deepEqual(
    running.steps.map((step) => [step.label, step.state]),
    [
      ["Creating the sandbox", "done"],
      ["Cloning the repository", "current"],
    ],
  );
  assert.equal(running.ready, false);
  const cut = service.view(block, false);
  assert.equal(cut.steps[1].state, "stopped");
  assert.equal(cut.steps[0].state, "done");
});

test("a block that reached ready is one line and every step is done", () => {
  const block = setupBlock(
    project([
      user,
      setup("creating", 2),
      setup("installing", 3),
      setup("ready", 4),
    ]),
  )!;
  const view = service.view(block, true);
  assert.equal(view.ready, true);
  assert.equal(view.summary, "Sandbox ready");
  assert.ok(view.steps.every((step) => step.state === "done"));
  assert.equal(view.steps.at(-1)?.label, "Sandbox ready");
});

test("a run that ends in an error leaves a stopped block before the error", () => {
  const blocks = project([
    user,
    setup("cloning", 2),
    {
      type: "error",
      message: "The repository could not be cloned.",
      t: 3,
      seq: 3,
    },
  ]);
  assert.deepEqual(
    blocks.map((block) => block.type),
    ["user", "setup", "error"],
  );
  assert.equal(
    service.view(setupBlock(blocks)!, false).steps[0].state,
    "stopped",
  );
});

test("the newest sandbox id named by a setup event is found", () => {
  const blocks = project([
    user,
    setup("creating", 2, { sandboxId: "sb-1" }),
    setup("ready", 3, { sandboxId: "sb-1" }),
  ]);
  assert.equal(service.latestSandboxId(blocks), "sb-1");
  assert.equal(service.latestSandboxId(project([user])), undefined);
});
