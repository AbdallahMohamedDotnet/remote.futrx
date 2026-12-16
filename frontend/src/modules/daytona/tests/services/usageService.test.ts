import assert from "node:assert/strict";
import { test } from "vitest";
import { usageService } from "@/modules/daytona/services/usageService.ts";

test("absent optional fields are left out", () => {
  const view = usageService.view({ sandboxes: 2, maxSandboxes: 10 });
  assert.equal(view.sandboxes.text, "2 of 10");
  assert.equal(view.spend, null);
  assert.deepEqual(view.facts, []);
  assert.deepEqual(view.warnings, []);
});

test("spend, period and warnings are formatted when present", () => {
  const now = 1_700_000_000_000;
  const view = usageService.view(
    {
      sandboxes: 1,
      maxSandboxes: 0,
      spentCents: 500,
      monthlyLimitCents: 1000,
      periodStart: now - 86_400_000,
      exceededAt: now - 1000,
      stopAt: now + 60_000,
    },
    now,
  );
  assert.match(view.spend?.text.replace(/\s/g, "") ?? "", /\$5\.00of\$10\.00/);
  assert.equal(view.sandboxes.text, "1");
  assert.equal(view.warnings.length, 2);
  assert.match(view.warnings[1], /^Daytona will stop sandboxes on /);
  assert.equal(view.facts.length, 1);
});
