import assert from "node:assert/strict";
import { test } from "vitest";
import { ApiError } from "@/core/errors/apiError.ts";
import { DaytonaChatOptionsController } from "@/modules/daytona/state/memory/daytonaChatOptionsController.ts";
import { createDaytonaChatOptionsStore } from "@/modules/daytona/state/memory/daytonaChatOptionsStore.ts";
import type { DaytonaChatOptions } from "@/modules/daytona/models/daytona.ts";

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (cause: unknown) => void;
  const promise = new Promise<T>((done, fail) => {
    resolve = done;
    reject = fail;
  });
  return { promise, resolve, reject };
}

const options = (available: boolean): DaytonaChatOptions => ({
  available,
  providers: [],
  repository: {
    origin: "",
    branch: "",
    commit: "",
    dirty: false,
    unpushed: false,
  },
  sendsProjectSecrets: false,
});

function setup(read: (projectId: string) => Promise<DaytonaChatOptions>) {
  const store = createDaytonaChatOptionsStore();
  const asked: string[] = [];
  const controller = new DaytonaChatOptionsController(
    {
      chatOptions: (projectId) => {
        asked.push(projectId);
        return read(projectId);
      },
    },
    store,
    "p1",
  );
  return { asked, store, controller };
}

test("it reads the options of its project", async () => {
  const { asked, store, controller } = setup(async () => options(true));
  await controller.load();
  assert.deepEqual(asked, ["p1"]);
  assert.equal(store.getState().options?.available, true);
  assert.equal(store.getState().loading, false);
});

test("a failed read keeps the options that were found and says so", async () => {
  let fail = false;
  const { store, controller } = setup(async () => {
    if (fail) throw new ApiError("unreachable", 502);
    return options(true);
  });
  await controller.load();
  fail = true;
  await controller.load();
  assert.equal(store.getState().options?.available, true);
  assert.equal(store.getState().error, "unreachable");
  assert.equal(store.getState().loading, false);
});

test("a read that becomes unavailable replaces the options", async () => {
  let available = true;
  const { store, controller } = setup(async () => options(available));
  await controller.load();
  available = false;
  await controller.load();
  assert.equal(store.getState().options?.available, false);
});

test("only the latest read may publish, and a disposed one never does", async () => {
  const calls: ReturnType<typeof deferred<DaytonaChatOptions>>[] = [];
  const { store, controller } = setup(() => {
    const call = deferred<DaytonaChatOptions>();
    calls.push(call);
    return call.promise;
  });
  const first = controller.load();
  const second = controller.load();
  calls[1].resolve(options(true));
  await second;
  calls[0].resolve(options(false));
  await first;
  assert.equal(store.getState().options?.available, true);
  const third = controller.load();
  controller.dispose();
  calls[2].resolve(options(false));
  await third;
  assert.equal(store.getState().options?.available, true);
});
