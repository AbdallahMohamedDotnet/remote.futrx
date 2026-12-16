import assert from "node:assert/strict";
import { test } from "vitest";
import { ApiError } from "@/core/errors/apiError.ts";
import { SandboxListController } from "@/modules/daytona/state/memory/sandboxListController.ts";
import { createSandboxListStore } from "@/modules/daytona/state/memory/sandboxListStore.ts";
import type { Sandbox, SandboxPage } from "@/modules/daytona/models/daytona.ts";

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
  const lists: {
    scope: string;
    cursor?: string;
    done: ReturnType<typeof deferred<SandboxPage>>;
  }[] = [];
  const gets = new Map<string, ReturnType<typeof deferred<Sandbox>>[]>();
  let active = 0;
  let peak = 0;
  const store = createSandboxListStore();
  const controller = new SandboxListController(
    {
      list: (scope, options) => {
        const done = deferred<SandboxPage>();
        lists.push({ scope, cursor: options.cursor, done });
        return done.promise;
      },
      get: (id) => {
        const done = deferred<Sandbox>();
        gets.set(id, [...(gets.get(id) ?? []), done]);
        active++;
        peak = Math.max(peak, active);
        return done.promise.finally(() => active--);
      },
    },
    store,
  );
  return { lists, gets, store, controller, peak: () => peak };
}

const flush = () => new Promise((resolve) => setTimeout(resolve, 0));

test("a late answer from the previous scope never lands", async () => {
  const { lists, store, controller } = setup();
  const mine = controller.refresh();
  const all = controller.setScope("all");
  lists[1].done.resolve({ sandboxes: [sandbox({ id: "all-1" })] });
  await all;
  lists[0].done.resolve({ sandboxes: [sandbox({ id: "mine-1" })] });
  await mine;
  assert.equal(store.getState().scope, "all");
  assert.deepEqual(
    store.getState().sandboxes.map((item) => item.id),
    ["all-1"],
  );
});

test("load more appends without duplicates and keeps rows on failure", async () => {
  const { lists, store, controller } = setup();
  const first = controller.refresh();
  lists[0].done.resolve({
    sandboxes: [sandbox({ id: "a" }), sandbox({ id: "b" })],
    nextCursor: "c1",
  });
  await first;
  const more = controller.loadMore();
  assert.equal(lists[1].cursor, "c1");
  lists[1].done.resolve({
    sandboxes: [sandbox({ id: "b" }), sandbox({ id: "c" })],
  });
  await more;
  assert.deepEqual(
    store.getState().sandboxes.map((item) => item.id),
    ["a", "b", "c"],
  );
  assert.equal(store.getState().cursor, "");
  const refresh = controller.refresh();
  lists[2].done.reject(new Error("down"));
  await refresh;
  assert.equal(store.getState().error, "down");
  assert.equal(store.getState().sandboxes.length, 3);
});

test("polling updates changing rows, drops a 404 row and never overlaps", async () => {
  const { lists, gets, store, controller } = setup();
  const first = controller.refresh();
  lists[0].done.resolve({
    sandboxes: [
      sandbox({ id: "a", state: "starting" }),
      sandbox({ id: "b", state: "stopping" }),
      sandbox({ id: "c", state: "started" }),
    ],
  });
  await first;
  const round = controller.pollRound();
  const overlapping = controller.pollRound();
  await flush();
  assert.equal(gets.size, 2);
  gets.get("a")![0].resolve(sandbox({ id: "a", state: "started" }));
  gets.get("b")![0].reject(new ApiError("gone", 404));
  await Promise.all([round, overlapping]);
  assert.deepEqual(
    store.getState().sandboxes.map((item) => [item.id, item.state]),
    [
      ["a", "started"],
      ["c", "started"],
    ],
  );
});

test("polling asks for at most six sandboxes at a time", async () => {
  const { lists, gets, controller, peak } = setup();
  const first = controller.refresh();
  lists[0].done.resolve({
    sandboxes: Array.from({ length: 10 }, (_, index) =>
      sandbox({ id: `s${index}`, state: "starting" }),
    ),
  });
  await first;
  const round = controller.pollRound();
  await flush();
  assert.equal(peak(), 6);
  for (let step = 0; step < 10; step++) {
    await flush();
    for (const [id, calls] of gets)
      for (const call of calls) call.resolve(sandbox({ id, state: "started" }));
  }
  await round;
  assert.equal(peak(), 6);
});

test("five failed rounds stop live updates without wiping the list", async () => {
  const { lists, gets, store, controller } = setup();
  const first = controller.refresh();
  lists[0].done.resolve({
    sandboxes: [sandbox({ id: "a", state: "starting" })],
  });
  await first;
  for (let round = 0; round < 5; round++) {
    const running = controller.pollRound();
    await flush();
    gets.get("a")![round].reject(new Error("offline"));
    await running;
  }
  assert.equal(store.getState().pollStopped, true);
  assert.equal(store.getState().sandboxes.length, 1);
  controller.resumePolling();
  assert.equal(store.getState().pollStopped, false);
});

test("a created sandbox goes first without duplicating", async () => {
  const { lists, store, controller } = setup();
  const first = controller.refresh();
  lists[0].done.resolve({ sandboxes: [sandbox({ id: "a" })] });
  await first;
  controller.add(sandbox({ id: "n" }));
  controller.add(sandbox({ id: "a", name: "again" }));
  assert.deepEqual(
    store.getState().sandboxes.map((item) => item.id),
    ["a", "n"],
  );
});
