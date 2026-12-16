import assert from "node:assert/strict";
import { test } from "vitest";
import { ApiError } from "@/core/errors/apiError.ts";
import { SandboxCreateSubmission } from "@/modules/daytona/state/memory/sandboxCreateSubmission.ts";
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

const request = { name: "box", cpu: 1, memoryGiB: 2, diskGiB: 10 };

function setup() {
  const sent: {
    key: string;
    body: string;
    done: ReturnType<typeof deferred<Sandbox>>;
  }[] = [];
  let counter = 0;
  const submission = new SandboxCreateSubmission(
    {
      create: (body, key) => {
        const done = deferred<Sandbox>();
        sent.push({ key, body: JSON.stringify(body), done });
        return done.promise;
      },
    },
    () => `key-${++counter}`,
  );
  return { sent, submission };
}

test("a second submit while one is in flight sends nothing", async () => {
  const { sent, submission } = setup();
  const first = submission.submit(request);
  const second = await submission.submit(request);
  assert.deepEqual(second, { kind: "busy" });
  assert.equal(sent.length, 1);
  sent[0].done.resolve(sandbox());
  assert.equal((await first).kind, "created");
});

test("the same request keeps its key through an unconfirmed result", async () => {
  const { sent, submission } = setup();
  const first = submission.submit(request);
  sent[0].done.reject(new ApiError("gateway", 502));
  assert.deepEqual(await first, {
    kind: "unconfirmed",
    message: "gateway",
  });
  const retry = submission.submit(request);
  sent[1].done.reject(new TypeError("Failed to fetch"));
  assert.deepEqual(await retry, { kind: "unconfirmed" });
  assert.equal(sent[0].key, "key-1");
  assert.equal(sent[1].key, "key-1");
});

test("a changed request after a refusal gets a new key; an unchanged one reuses it", async () => {
  const { sent, submission } = setup();
  const first = submission.submit(request);
  sent[0].done.reject(new ApiError("name taken", 409));
  assert.deepEqual(await first, { kind: "definite", message: "name taken" });
  const same = submission.submit(request);
  sent[1].done.reject(new ApiError("name taken", 409));
  await same;
  const changed = submission.submit({ ...request, name: "other" });
  sent[2].done.resolve(sandbox());
  await changed;
  assert.deepEqual(
    sent.map((item) => item.key),
    ["key-1", "key-1", "key-2"],
  );
});

test("a success ends the request, so the next one starts fresh", async () => {
  const { sent, submission } = setup();
  const first = submission.submit(request);
  sent[0].done.resolve(sandbox());
  await first;
  const next = submission.submit(request);
  sent[1].done.resolve(sandbox());
  await next;
  assert.deepEqual(
    sent.map((item) => item.key),
    ["key-1", "key-2"],
  );
});
