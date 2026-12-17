import assert from "node:assert/strict";
import { test } from "vitest";
import { limitsFormService as service } from "@/modules/daytona/services/limitsFormService.ts";
import type { DaytonaLimits } from "@/modules/daytona/models/daytona.ts";

const limits = (overrides: Partial<DaytonaLimits> = {}): DaytonaLimits => ({
  enabled: false,
  maxSandboxesPerUser: 3,
  maxSandboxes: 10,
  maxCpu: 4,
  maxMemoryGiB: 8,
  maxDiskGiB: 20,
  idleMinutes: 15,
  allowedImages: [],
  network: { blockAll: false, allowDomains: [], allowCidrs: [] },
  sendProjectSecrets: false,
  ...overrides,
});

test("lines are trimmed, blanks dropped and repeats removed", () => {
  assert.deepEqual(service.lines(" a \n\n b\r\na\n"), ["a", "b"]);
});

test("an unchanged draft is not dirty, and key order does not matter", () => {
  const saved = limits({ allowedImages: ["a", "b"] });
  assert.equal(service.isDirty(service.toDraft(saved), saved), false);
  const draft = { ...service.toDraft(saved), maxCpu: "2" };
  assert.equal(service.isDirty(draft, saved), true);
});

test("validation reports the line of a bad domain or range", () => {
  const draft = {
    ...service.toDraft(limits()),
    blockAll: true,
    allowDomains: "example.com\n*.good.io\nnot a domain",
    allowCidrs: "10.0.0.0/8\n::1/128\n300.1.1.1/8\n10.0.0.0",
  };
  const { errors, limits: parsed } = service.validate(draft);
  assert.equal(parsed, undefined);
  assert.match(errors.allowDomains ?? "", /Line 3: "not a domain"/);
  assert.match(errors.allowCidrs ?? "", /Line 3: "300\.1\.1\.1\/8"/);
  assert.match(errors.allowCidrs ?? "", /Line 4: "10\.0\.0\.0"/);
  assert.doesNotMatch(errors.allowCidrs ?? "", /Line 1|Line 2/);
});

test("numbers must be whole, and CPU a multiple of 0.5", () => {
  const draft = {
    ...service.toDraft(limits()),
    maxSandboxes: "1.5",
    maxCpu: "0.7",
    idleMinutes: "0",
  };
  const { errors } = service.validate(draft);
  assert.ok(errors.maxSandboxes && errors.maxCpu && errors.idleMinutes);
});

test("turning the block off sends empty lists and warns first", () => {
  const draft = {
    ...service.toDraft(
      limits({
        network: { blockAll: true, allowDomains: ["a.io"], allowCidrs: [] },
      }),
    ),
    blockAll: false,
  };
  assert.equal(service.willClearAllowLists(draft), true);
  const next = service.toLimits(draft, limits({ enabled: true }));
  assert.deepEqual(next?.network, {
    blockAll: false,
    allowDomains: [],
    allowCidrs: [],
  });
  assert.equal(next?.enabled, true);
});

test("suggestions skip listed images and adding appends one line", () => {
  const draft = { ...service.toDraft(limits()), allowedImages: "a" };
  assert.deepEqual(service.unlistedImages(draft, ["a", "b", "b"]), ["b"]);
  assert.equal(service.withImage(draft, "b").allowedImages, "a\nb");
});

test("sending project secrets is saved and counts as a change", () => {
  const saved = limits();
  const draft = { ...service.toDraft(saved), sendProjectSecrets: true };
  assert.equal(service.toDraft(saved).sendProjectSecrets, false);
  assert.equal(service.isDirty(draft, saved), true);
  assert.equal(service.toLimits(draft, saved)?.sendProjectSecrets, true);
});
