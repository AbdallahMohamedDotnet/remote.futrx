import assert from "node:assert/strict";
import { test } from "vitest";
import { DaytonaStatusService } from "@/modules/daytona/state/memory/daytonaStatusService.ts";
import { createDaytonaStatusStore } from "@/modules/daytona/state/memory/daytonaStatusStore.ts";
import type {
  DaytonaCan,
  DaytonaStatus,
} from "@/modules/daytona/models/daytona.ts";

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

const status = (
  overrides: Partial<Omit<DaytonaStatus, "can">> & {
    can?: Partial<DaytonaCan>;
  } = {},
): DaytonaStatus => {
  const { can, ...rest } = overrides;
  return {
    configured: true,
    enabled: true,
    reachable: true,
    ...rest,
    can: {
      manageConnection: false,
      viewAll: false,
      manageAll: false,
      create: false,
      manageImages: false,
      viewUsage: false,
      ...can,
    },
  };
};

function setup() {
  const calls: ReturnType<typeof deferred<DaytonaStatus>>[] = [];
  const store = createDaytonaStatusStore();
  const service = new DaytonaStatusService(
    {
      status: () => {
        const call = deferred<DaytonaStatus>();
        calls.push(call);
        return call.promise;
      },
    },
    store,
  );
  return { calls, store, service };
}

test("concurrent loads share one request", async () => {
  const { calls, service, store } = setup();
  const first = service.load();
  const second = service.load();
  assert.equal(calls.length, 1);
  calls[0].resolve(status());
  await Promise.all([first, second]);
  assert.equal(store.getState().status?.configured, true);
  assert.equal(store.getState().loading, false);
});

test("a reload after a change supersedes a load already under way", async () => {
  const { calls, service, store } = setup();
  const stale = service.load();
  const fresh = service.reload();
  assert.equal(calls.length, 2);
  calls[1].resolve(status({ enabled: true }));
  await fresh;
  calls[0].resolve(status({ enabled: false }));
  await stale;
  assert.equal(store.getState().status?.enabled, true);
});

test("a failed load is an error that keeps what was known", async () => {
  const { calls, service, store } = setup();
  const first = service.load();
  calls[0].resolve(status());
  await first;
  const failing = service.reload();
  calls[1].reject(new Error("offline"));
  await failing;
  assert.equal(store.getState().error, "offline");
  assert.ok(store.getState().status);
});
