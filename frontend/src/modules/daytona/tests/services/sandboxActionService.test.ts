import assert from "node:assert/strict";
import { test } from "vitest";
import { sandboxActionService as actions } from "@/modules/daytona/services/sandboxActionService.ts";
import type { Sandbox } from "@/modules/daytona/models/daytona.ts";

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

test("actions are exactly the server's list, in a fixed order, minus unknown names", () => {
  const item = sandbox({
    actions: ["delete", "stop", "reboot", "start", "pause"],
  });
  assert.deepEqual(actions.available(item, true), [
    "start",
    "pause",
    "stop",
    "delete",
  ]);
});

test("a turned-off connection hides start and resume only", () => {
  const item = sandbox({ actions: ["start", "resume", "stop", "delete"] });
  assert.deepEqual(actions.available(item, false), ["stop", "delete"]);
});
