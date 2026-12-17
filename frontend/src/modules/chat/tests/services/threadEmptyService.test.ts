import assert from "node:assert/strict";
import { test } from "vitest";
import { threadEmptyService } from "@/modules/chat/services/threadEmptyService.ts";

const empty = {
  status: "ready" as const,
  blockCount: 0,
  hasOlder: false,
  hasNewer: false,
  error: null,
};

test("a loaded thread with nothing in it is empty", () => {
  assert.equal(threadEmptyService.isEmpty(empty), true);
});

test("anything else is not", () => {
  assert.equal(
    threadEmptyService.isEmpty({ ...empty, status: "loading" }),
    false,
  );
  assert.equal(threadEmptyService.isEmpty({ ...empty, blockCount: 1 }), false);
  assert.equal(threadEmptyService.isEmpty({ ...empty, hasOlder: true }), false);
  assert.equal(threadEmptyService.isEmpty({ ...empty, hasNewer: true }), false);
  assert.equal(threadEmptyService.isEmpty({ ...empty, error: "x" }), false);
});
