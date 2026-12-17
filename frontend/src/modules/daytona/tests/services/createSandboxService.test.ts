import assert from "node:assert/strict";
import { test } from "vitest";
import { ApiError } from "@/core/errors/apiError.ts";
import { createSandboxService as service } from "@/modules/daytona/services/createSandboxService.ts";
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

const image = (name: string, status = "ready", extra = {}) => ({
  id: name,
  name,
  status,
  ...extra,
});

test("defaults never exceed the limits", () => {
  const values = service.initialValues(
    limits({ maxCpu: 0.5, maxMemoryGiB: 1 }),
  );
  assert.equal(values.cpu, "0.5");
  assert.equal(values.memoryGiB, "1");
  assert.equal(values.diskGiB, "10");
  assert.equal(values.idleMinutes, "15");
});

test("an empty allow list makes the image optional with a default option", () => {
  const choices = service.imageChoices(limits(), [
    image("a", "ready", { default: true }),
    image("b", "building"),
  ]);
  assert.equal(choices.required, false);
  assert.equal(choices.options[0].label, "Default image (a)");
  assert.equal(choices.options[2].disabled, true);
});

test("an allow list restricts the options and needs a usable one", () => {
  const allowed = limits({ allowedImages: ["b"] });
  const choices = service.imageChoices(allowed, [image("a"), image("b")]);
  assert.deepEqual(
    choices.options.map((option) => option.value),
    ["b"],
  );
  assert.equal(choices.required, true);
  assert.equal(choices.unavailable, null);
  assert.match(
    service.imageChoices(allowed, [image("a")]).unavailable ?? "",
    /administrator/,
  );
});

test("validation blocks bad names and values above the limits", () => {
  const base = service.initialValues(limits());
  const choices = service.imageChoices(limits(), []);
  const check = (patch: object) =>
    service.validate({ ...base, name: "ok-1", ...patch }, limits(), choices);
  assert.ok(check({}).request);
  assert.ok(check({ name: "" }).errors.name);
  assert.ok(check({ name: "-bad" }).errors.name);
  assert.ok(check({ name: "bad-" }).errors.name);
  assert.ok(check({ name: "a".repeat(64) }).errors.name);
  assert.ok(check({ name: "has space" }).errors.name);
  assert.ok(check({ cpu: "5" }).errors.cpu);
  assert.ok(check({ cpu: "0.25" }).errors.cpu);
  assert.ok(check({ cpu: "1.2" }).errors.cpu);
  assert.ok(check({ memoryGiB: "9" }).errors.memoryGiB);
  assert.ok(check({ memoryGiB: "1.5" }).errors.memoryGiB);
  assert.ok(check({ diskGiB: "0" }).errors.diskGiB);
  assert.ok(check({ idleMinutes: "0" }).errors.idleMinutes);
});

test("idle minutes above the limit are refused, and a zero limit means none", () => {
  const choices = service.imageChoices(limits(), []);
  const check = (max: number, idleMinutes: string) =>
    service.validate(
      {
        ...service.initialValues(limits()),
        name: "ok",
        idleMinutes,
      },
      limits({ idleMinutes: max }),
      choices,
    );
  assert.equal(check(15, "16").errors.idleMinutes, "The limit is 15.");
  assert.ok(check(15, "15").request);
  assert.ok(check(0, "500").request);
});

test("the first invalid field follows the order on screen", () => {
  assert.equal(
    service.firstInvalid({ idleMinutes: "x", image: "y", cpu: "z" }),
    "image",
  );
  assert.equal(service.firstInvalid({}), null);
});

test("the request omits blank optional fields and trims the name", () => {
  const values = {
    ...service.initialValues(limits()),
    name: " box ",
    idleMinutes: "",
  };
  const { request } = service.validate(
    values,
    limits(),
    service.imageChoices(limits(), []),
  );
  assert.equal(
    JSON.stringify(request),
    '{"name":"box","cpu":1,"memoryGiB":2,"diskGiB":10}',
  );
});

test("an image is required once the administrator restricted them", () => {
  const allowed = limits({ allowedImages: ["a"] });
  const choices = service.imageChoices(allowed, [image("a")]);
  const values = { ...service.initialValues(allowed), name: "box" };
  assert.ok(service.validate(values, allowed, choices).errors.image);
  assert.equal(
    service.validate({ ...values, image: "a" }, allowed, choices).request
      ?.image,
    "a",
  );
});

test("outcome classes: refused, permission and unconfirmed", () => {
  assert.deepEqual(service.outcome(new ApiError("name taken", 409)), {
    kind: "definite",
    message: "name taken",
  });
  assert.deepEqual(service.outcome(new ApiError("off", 503)), {
    kind: "definite",
    message: "off",
  });
  assert.match(
    (service.outcome(new ApiError("no", 403), "Web") as { message: string })
      .message,
    /sandboxes in Web\. Choose another project/,
  );
  assert.match(
    (service.outcome(new ApiError("no", 403)) as { message: string }).message,
    /without a project/,
  );
  for (const status of [500, 502, 504])
    assert.deepEqual(service.outcome(new ApiError("budget used up", status)), {
      kind: "unconfirmed",
      message: "budget used up",
    });
  assert.deepEqual(
    service.outcome(
      new ApiError(
        "Retry with the same Idempotency-Key or check the list.",
        502,
      ),
    ),
    { kind: "unconfirmed" },
  );
  assert.deepEqual(service.outcome(new ApiError("502", 502)), {
    kind: "unconfirmed",
  });
  assert.deepEqual(service.outcome(new TypeError("Failed to fetch")), {
    kind: "unconfirmed",
  });
});
