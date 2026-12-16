import assert from "node:assert/strict";
import { test } from "vitest";
import { ApiError } from "@/core/errors/apiError.ts";
import { SandboxDetailController } from "@/modules/daytona/state/memory/sandboxDetailController.ts";
import { createSandboxDetailStore } from "@/modules/daytona/state/memory/sandboxDetailStore.ts";
import type { Sandbox } from "@/modules/daytona/models/daytona.ts";

/** A promise settled by hand, to order responses in race tests. */
function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (cause: unknown) => void;
  const promise = new Promise<T>((done, fail) => {
    resolve = done;
    reject = fail;
  });
  return { promise, resolve, reject };
}

const sandbox = (overrides: Partial<Sandbox> = {}): Sandbox => ({
  id: "sb-1",
  name: "alpha",
  state: "started",
  image: "ubuntu",
  cpu: 1,
  memoryGiB: 2,
  diskGiB: 10,
  region: "eu",
  createdAt: 1_700_000_000_000,
  updatedAt: 1_700_000_100_000,
  actions: ["stop", "delete"],
  owned: true,
  managed: true,
  ...overrides,
});

function setup() {
  const gets: { id: string; done: ReturnType<typeof deferred<Sandbox>> }[] = [];
  const acts: ReturnType<typeof deferred<Sandbox>>[] = [];
  const removals: ReturnType<typeof deferred<void>>[] = [];
  const store = createSandboxDetailStore();
  const controller = new SandboxDetailController(
    {
      get: (id) => {
        const done = deferred<Sandbox>();
        gets.push({ id, done });
        return done.promise;
      },
      act: () => {
        const done = deferred<Sandbox>();
        acts.push(done);
        return done.promise;
      },
      remove: () => {
        const done = deferred<void>();
        removals.push(done);
        return done.promise;
      },
    },
    store,
  );
  return { gets, acts, removals, store, controller };
}

test("late answers for another id never land", async () => {
  const { gets, store, controller } = setup();
  const first = controller.open("one");
  const second = controller.open("two");
  gets[1].done.resolve(sandbox({ id: "two" }));
  await second;
  gets[0].done.resolve(sandbox({ id: "one" }));
  await first;
  assert.equal(store.getState().sandbox?.id, "two");
});

test("a read that began before an action finished cannot overwrite its answer", async () => {
  const { gets, acts, store, controller } = setup();
  const opening = controller.open("sb-1");
  gets[0].done.resolve(sandbox({ state: "stopping" }));
  await opening;
  const poll = controller.pollRound();
  assert.equal(gets.length, 2);
  const action = controller.run("pause");
  acts[0].resolve(sandbox({ state: "paused" }));
  await action;
  gets[1].done.resolve(sandbox({ state: "stopping" }));
  await poll;
  assert.equal(store.getState().sandbox?.state, "paused");
});

test("only one action runs at a time and a failure shows then refetches", async () => {
  const { gets, acts, store, controller } = setup();
  const opening = controller.open("sb-1");
  gets[0].done.resolve(sandbox());
  await opening;
  const first = controller.run("pause");
  await controller.run("stop");
  assert.equal(acts.length, 1);
  assert.equal(store.getState().pending, "pause");
  acts[0].reject(new ApiError("already stopped", 409));
  const done = first;
  await new Promise((resolve) => setTimeout(resolve, 0));
  assert.equal(store.getState().actionError, "already stopped");
  assert.equal(store.getState().pending, null);
  assert.equal(gets.length, 2);
  gets[1].done.resolve(sandbox({ state: "stopped" }));
  await done;
  assert.equal(store.getState().sandbox?.state, "stopped");
});

test("a missing sandbox shows as not found", async () => {
  const { gets, store, controller } = setup();
  const opening = controller.open("x");
  gets[0].done.reject(new ApiError("nope", 404));
  await opening;
  assert.equal(store.getState().notFound, true);
  assert.equal(store.getState().error, null);
});

test("delete outcomes: deleted, gone already, refused and unconfirmed refetch", async () => {
  const { gets, removals, store, controller } = setup();
  const opening = controller.open("sb-1");
  gets[0].done.resolve(sandbox());
  await opening;

  const ok = controller.remove();
  removals[0].resolve();
  assert.deepEqual(await ok, { kind: "deleted" });

  const gone = controller.remove();
  removals[1].reject(new ApiError("not found", 404));
  assert.deepEqual(await gone, { kind: "deleted" });
  assert.equal(gets.length, 1);

  const refused = controller.remove();
  removals[2].reject(new ApiError("busy", 409));
  await new Promise((resolve) => setTimeout(resolve, 0));
  assert.equal(gets.length, 2);
  gets[1].done.resolve(sandbox({ state: "starting" }));
  assert.deepEqual(await refused, { kind: "failed", message: "busy" });
  assert.equal(store.getState().sandbox?.state, "starting");

  const lost = controller.remove();
  removals[3].reject(new ApiError("bad gateway", 502));
  const result = lost;
  await new Promise((resolve) => setTimeout(resolve, 0));
  assert.equal(gets.length, 3);
  gets[2].done.resolve(sandbox({ state: "destroying" }));
  assert.deepEqual(await result, { kind: "unconfirmed" });
  assert.match(store.getState().actionError ?? "", /may still be in progress/);
});

test("a delete that finishes after the page was left is not for the current page", async () => {
  const { gets, removals, controller } = setup();
  const opening = controller.open("sb-1");
  gets[0].done.resolve(sandbox());
  await opening;
  assert.equal(controller.isCurrent("sb-1"), true);

  const left = controller.remove();
  controller.dispose();
  removals[0].resolve();
  assert.deepEqual(await left, { kind: "deleted" });
  assert.equal(controller.isCurrent("sb-1"), false);

  const reopening = controller.open("sb-1");
  const moved = controller.remove();
  const next = controller.open("sb-2");
  removals[1].resolve();
  await moved;
  assert.equal(controller.isCurrent("sb-1"), false);
  assert.equal(controller.isCurrent("sb-2"), true);
  gets[1].done.resolve(sandbox());
  gets[2].done.resolve(sandbox({ id: "sb-2" }));
  await Promise.all([reopening, next]);
});

test("repeated poll failures stop live updates", async () => {
  const { gets, store, controller } = setup();
  const opening = controller.open("sb-1");
  gets[0].done.resolve(sandbox({ state: "starting" }));
  await opening;
  for (let round = 1; round <= 5; round++) {
    const running = controller.pollRound();
    gets[round].done.reject(new Error("offline"));
    await running;
  }
  assert.equal(store.getState().pollStopped, true);
  assert.equal(store.getState().sandbox?.state, "starting");
});
