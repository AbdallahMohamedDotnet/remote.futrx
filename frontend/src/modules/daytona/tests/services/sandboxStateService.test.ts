import assert from "node:assert/strict";
import { test } from "vitest";
import { sandboxStateService } from "@/modules/daytona/services/sandboxStateService.ts";

test("every contract state belongs to one filter and unknown ones are unknown", () => {
  const groups: Record<string, string> = {
    started: "started",
    queued: "starting",
    creating: "starting",
    starting: "starting",
    pausing: "paused",
    paused: "paused",
    stopping: "stopped",
    stopped: "stopped",
    destroying: "deleting",
    destroyed: "deleting",
    error: "error",
    unknown: "unknown",
    "archiving-soon": "unknown",
  };
  for (const [state, group] of Object.entries(groups))
    assert.equal(sandboxStateService.filterId(state), group, state);
});

test("unrecognised states render as their own name and do not poll", () => {
  assert.equal(sandboxStateService.label("started"), "Running");
  assert.equal(sandboxStateService.label("archiving-soon"), "archiving-soon");
  assert.equal(sandboxStateService.isTransitional("archiving-soon"), false);
  assert.equal(sandboxStateService.isTransitional("pausing"), true);
  assert.equal(sandboxStateService.tone("archiving-soon"), "idle");
});
