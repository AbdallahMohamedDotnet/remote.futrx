import assert from "node:assert/strict";
import { test } from "vitest";
import { ApiError } from "@/core/errors/apiError.ts";
import { DaytonaConnectionController } from "@/modules/daytona/state/memory/daytonaConnectionController.ts";
import { createDaytonaConnectionStore } from "@/modules/daytona/state/memory/daytonaConnectionStore.ts";
import type {
  DaytonaConnection,
  DaytonaLimits,
} from "@/modules/daytona/models/daytona.ts";

const connection = (keySet: boolean): DaytonaConnection => ({
  apiUrl: "https://app.daytona.io/api",
  keySet,
  instanceId: "i-1",
  modelKeys: [],
  sshHostKeys: [],
});
const limits: DaytonaLimits = {
  enabled: true,
  maxSandboxesPerUser: 3,
  maxSandboxes: 10,
  maxCpu: 4,
  maxMemoryGiB: 8,
  maxDiskGiB: 20,
  idleMinutes: 15,
  allowedImages: [],
  network: { blockAll: false, allowDomains: [], allowCidrs: [] },
  sendProjectSecrets: false,
};

function setup(overrides: { connection?: () => Promise<DaytonaConnection> }) {
  const calls = { limits: 0, images: 0, changed: 0 };
  const store = createDaytonaConnectionStore();
  const controller = new DaytonaConnectionController(
    {
      connection: overrides.connection ?? (async () => connection(false)),
      saveConnection: async () => connection(true),
      deleteConnection: async () => [],
      testConnection: async () => {
        throw new Error("unused");
      },
      limits: async () => {
        calls.limits++;
        return limits;
      },
      saveLimits: async (next) => next,
      images: async () => {
        calls.images++;
        return {
          images: [{ id: "1", name: `img-${calls.images}`, status: "ready" }],
        };
      },
      saveModelKey: async () => {},
      deleteModelKey: async () => {},
      confirmSshHostKey: async () => {},
    },
    store,
    () => {
      calls.changed++;
    },
  );
  return { calls, store, controller };
}

test("saving a connection reads the limits and images again", async () => {
  const { calls, store, controller } = setup({});
  await controller.load();
  assert.equal(calls.limits, 0);
  assert.equal(await controller.saveConnection({ apiKey: "k" }), true);
  assert.deepEqual(store.getState().imageNames, ["img-1"]);
  assert.equal(await controller.saveConnection({ apiKey: "k2" }), true);
  assert.deepEqual(store.getState().imageNames, ["img-2"]);
  assert.equal(calls.limits, 2);
  assert.equal(calls.changed, 2);
  assert.equal(store.getState().saving, null);
  assert.deepEqual(store.getState().notice, {
    section: "connection",
    text: "Connection saved.",
  });
});

test("a failed re-read after a disconnect is a load error, not a failed disconnect", async () => {
  let reads = 0;
  const { store, calls, controller } = setup({
    connection: async () => {
      if (++reads === 1) return connection(true);
      throw new ApiError("unreachable", 502);
    },
  });
  await controller.load();
  assert.ok(store.getState().limits);
  await controller.disconnect();
  const state = store.getState();
  assert.equal(state.limits, null);
  assert.equal(state.imageNames, null);
  assert.equal(state.error, "unreachable");
  assert.equal(state.errors.disconnect, undefined);
  assert.equal(state.saving, null);
  assert.equal(calls.changed, 1);
});
