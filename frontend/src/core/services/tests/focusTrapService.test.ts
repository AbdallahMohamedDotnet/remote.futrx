import assert from "node:assert/strict";
import { test } from "vitest";
import { focusTrapService } from "@/core/services/focusTrapService.ts";

test("Tab wraps from the last control and from outside the dialog", () => {
  assert.equal(focusTrapService.wrap(2, 3, false), 0);
  assert.equal(focusTrapService.wrap(-1, 3, false), 0);
  assert.equal(focusTrapService.wrap(0, 3, false), null);
});

test("Shift+Tab wraps from the first control and from outside", () => {
  assert.equal(focusTrapService.wrap(0, 3, true), 2);
  assert.equal(focusTrapService.wrap(-1, 3, true), 2);
  assert.equal(focusTrapService.wrap(1, 3, true), null);
  assert.equal(focusTrapService.wrap(0, 0, true), null);
});
