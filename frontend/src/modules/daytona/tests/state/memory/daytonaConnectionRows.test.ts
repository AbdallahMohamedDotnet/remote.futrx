import assert from "node:assert/strict";
import { test } from "vitest";
import { ApiError } from "@/core/errors/apiError.ts";
import { DaytonaConnectionController } from "@/modules/daytona/state/memory/daytonaConnectionController.ts";
import { createDaytonaConnectionStore } from "@/modules/daytona/state/memory/daytonaConnectionStore.ts";
import type { DaytonaConnection } from "@/modules/daytona/models/daytona.ts";
import type { DaytonaConnectionApi } from "@/modules/daytona/models/daytonaPorts.ts";

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (cause: unknown) => void;
  const promise = new Promise<T>((done, fail) => {
    resolve = done;
    reject = fail;
  });
  return { promise, resolve, reject };
}

const connection = (hint: string): DaytonaConnection => ({
  apiUrl: "https://app.daytona.io/api",
  keySet: true,
  instanceId: "i-1",
  modelKeys: [{ provider: "anthropic", keySet: true, keyHint: hint }],
  sshHostKeys: [],
});

function setup(overrides: Partial<DaytonaConnectionApi> = {}) {
  const sent: unknown[] = [];
  let reads = 0;
  const store = createDaytonaConnectionStore();
  const controller = new DaytonaConnectionController(
    {
      connection: async () => connection(`read${++reads}`),
      saveConnection: async () => connection("x"),
      deleteConnection: async () => [],
      testConnection: async () => {
        throw new Error("unused");
      },
      limits: async () => {
        throw new Error("unused");
      },
      saveLimits: async (next) => next,
      images: async () => ({ images: [] }),
      saveModelKey: async (provider, apiKey) => {
        sent.push(["save", provider, apiKey]);
      },
      deleteModelKey: async (provider) => {
        sent.push(["delete", provider]);
      },
      confirmSshHostKey: async (key) => {
        sent.push(["confirm", key]);
      },
      ...overrides,
    },
    store,
    () => {},
  );
  return { sent, store, controller, reads: () => reads };
}

test("saving a key sends it, reads the connection again and keeps no key", async () => {
  const { sent, store, controller, reads } = setup();
  assert.equal(await controller.saveModelKey("anthropic", "sk-1"), true);
  assert.deepEqual(sent, [["save", "anthropic", "sk-1"]]);
  assert.equal(reads(), 1);
  assert.equal(store.getState().connection?.modelKeys[0].keyHint, "read1");
  assert.equal(store.getState().saving, null);
  assert.deepEqual(store.getState().notice, {
    section: "modelKey",
    text: "Key saved.",
  });
  assert.equal(JSON.stringify(store.getState()).includes("sk-1"), false);
});

test("a refused key keeps the old data and shows the error on its row", async () => {
  const { store, controller, reads } = setup({
    saveModelKey: async () => {
      throw new ApiError("The key was refused.", 400);
    },
  });
  store.getState().patch({ connection: connection("old1") });
  assert.equal(await controller.saveModelKey("anthropic", "bad"), false);
  const state = store.getState();
  assert.equal(state.connection?.modelKeys[0].keyHint, "old1");
  assert.equal(state.rowErrors.anthropic, "The key was refused.");
  assert.equal(state.saving, null);
  assert.equal(state.notice, null);
  assert.equal(reads(), 0);
});

test("a failed read after removing a key keeps the data and offers a retry", async () => {
  const { sent, store, controller } = setup({
    connection: async () => {
      throw new ApiError("unreachable", 502);
    },
  });
  store.getState().patch({ connection: connection("old1") });
  assert.equal(await controller.removeModelKey("anthropic"), true);
  assert.deepEqual(sent, [["delete", "anthropic"]]);
  assert.equal(store.getState().connection?.modelKeys[0].keyHint, "old1");
  assert.equal(store.getState().error, "unreachable");
  assert.equal(store.getState().saving, null);
});

test("confirming sends the displayed fingerprint", async () => {
  const { sent, controller } = setup();
  const shown = { host: "ssh.example", port: 2222, fingerprint: "SHA256:abc" };
  assert.equal(await controller.confirmHostKey(shown), true);
  assert.deepEqual(sent, [["confirm", shown]]);
});

test("a refused confirmation shows the server text and reads the keys again", async () => {
  const { store, controller, reads } = setup({
    confirmSshHostKey: async () => {
      throw new ApiError("The host key changed meanwhile.", 409);
    },
  });
  const shown = { host: "ssh.example", port: 2222, fingerprint: "SHA256:abc" };
  assert.equal(await controller.confirmHostKey(shown), false);
  assert.equal(
    store.getState().rowErrors["ssh.example:2222"],
    "The host key changed meanwhile.",
  );
  assert.equal(reads(), 1);
  assert.equal(store.getState().saving, null);
});

test("a second change waits for the first and an old answer is dropped", async () => {
  const slow = deferred<void>();
  const { sent, store, controller } = setup({
    saveModelKey: () => slow.promise,
  });
  const first = controller.saveModelKey("anthropic", "k1");
  assert.equal(store.getState().activeRow, "anthropic");
  assert.equal(await controller.removeModelKey("openai"), false);
  assert.deepEqual(sent, []);
  controller.dispose();
  slow.resolve();
  await first;
  assert.equal(store.getState().connection, null);
  assert.equal(store.getState().notice, null);
});

test("a disconnect keeps the names of secrets Daytona did not delete until the next action", async () => {
  const { store, controller } = setup({
    deleteConnection: async () => ["futrx-openai"],
  });
  await controller.disconnect();
  assert.deepEqual(store.getState().remainingSecrets, ["futrx-openai"]);
  assert.equal(store.getState().notice?.section, "disconnect");
  await controller.test().catch(() => {});
  assert.deepEqual(store.getState().remainingSecrets, []);
});

test("a refused removal keeps the row as it was and shows the server text", async () => {
  const { store, controller } = setup({
    deleteModelKey: async () => {
      throw new ApiError("a sandbox in Daytona still uses this key", 409);
    },
  });
  store.getState().patch({ connection: connection("old1") });
  assert.equal(await controller.removeModelKey("anthropic"), false);
  assert.equal(store.getState().connection?.modelKeys[0].keyHint, "old1");
  assert.equal(
    store.getState().rowErrors.anthropic,
    "a sandbox in Daytona still uses this key",
  );
});
