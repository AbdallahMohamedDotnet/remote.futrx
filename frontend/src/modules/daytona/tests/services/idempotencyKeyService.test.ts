import assert from "node:assert/strict";
import { test } from "vitest";
import { idempotencyKeyService } from "@/modules/daytona/services/idempotencyKeyService.ts";

test("uses randomUUID when present", () => {
  const key = idempotencyKeyService.create({
    randomUUID: () => "uuid",
    getRandomValues: (array) => array,
  });
  assert.equal(key, "uuid");
});

test("falls back to random bytes where randomUUID is missing", () => {
  const key = idempotencyKeyService.create({
    getRandomValues: (array) => {
      (array as unknown as Uint8Array).fill(171);
      return array;
    },
  });
  assert.equal(key, "ab".repeat(16));
});
