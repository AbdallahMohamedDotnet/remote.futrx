import assert from "node:assert/strict";
import { test } from "vitest";
import { connectionFormService as service } from "@/modules/daytona/services/connectionFormService.ts";

const unset = {
  apiUrl: "https://api.daytona.com",
  keySet: false,
  instanceId: "",
  modelKeys: [],
  sshHostKeys: [],
};
const saved = { ...unset, keySet: true, keyHint: "1a2b" };

test("urls must be https, or http on this machine", () => {
  assert.equal(service.urlError("https://api.daytona.com"), null);
  assert.equal(service.urlError("http://localhost:3000"), null);
  assert.equal(service.urlError("http://127.0.0.1"), null);
  assert.ok(service.urlError("http://example.com"));
  assert.ok(service.urlError("not a url"));
  assert.ok(service.urlError(""));
  assert.ok(service.urlError("ftp://x.io"));
});

test("a first connection needs the key and sends it with only what changed", () => {
  const empty = service.plan(unset, { apiUrl: unset.apiUrl, apiKey: "" });
  assert.equal(empty.input, null);
  assert.ok(empty.errors.apiKey);
  assert.deepEqual(
    service.plan(unset, { apiUrl: unset.apiUrl, apiKey: " k " }).input,
    { apiKey: "k" },
  );
});

test("changing the address of a saved connection needs the key again", () => {
  const plan = service.plan(saved, { apiUrl: "https://other.io", apiKey: "" });
  assert.equal(plan.keyRequiredForUrl, true);
  assert.equal(plan.input, null);
  assert.deepEqual(
    service.plan(saved, { apiUrl: "https://other.io", apiKey: "k" }).input,
    { apiUrl: "https://other.io", apiKey: "k" },
  );
});

test("an unchanged form has nothing to send and is not dirty", () => {
  const draft = service.toDraft(saved);
  assert.equal(service.plan(saved, draft).input, null);
  assert.equal(service.isDirty(saved, draft), false);
  assert.equal(service.isDirty(saved, { ...draft, apiKey: "x" }), true);
  assert.deepEqual(service.plan(saved, { ...draft, apiKey: "new" }).input, {
    apiKey: "new",
  });
});

test("the hint names the saved key's ending", () => {
  assert.equal(
    service.keyHint(saved),
    "The saved key ends in \u201c1a2b\u201d. Leave blank to keep it.",
  );
  assert.equal(
    service.keyHint({ ...saved, keyHint: undefined }),
    "A key is saved. Leave blank to keep it.",
  );
});
