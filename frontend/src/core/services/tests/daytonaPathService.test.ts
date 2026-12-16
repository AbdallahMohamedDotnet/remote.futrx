import assert from "node:assert/strict";
import { test } from "vitest";
import { daytonaPathService as paths } from "@/core/services/daytonaPathService.ts";

test("the pages keep their addresses", () => {
  for (const path of [
    "/settings/daytona",
    "/settings/daytona/images",
    "/settings/daytona/usage",
    "/settings/daytona/connection",
    "/settings/daytona/sandboxes/abc-123",
  ])
    assert.equal(paths.canonical(path), path);
  assert.equal(paths.canonical("/settings/daytona/"), "/settings/daytona");
});

test("unknown subpaths are not pages", () => {
  for (const path of [
    "/settings/daytona/other",
    "/settings/daytona/images/x",
    "/settings/daytona/sandboxes",
    "/settings/daytona/sandboxes/",
    "/settings/daytona/sandboxes/a/b",
    "/settings/daytona/sandboxes/a%2Fb",
    "/settings/daytona/sandboxes/%E0%A4%A",
    "/settings/daytona/sandboxes/%00",
  ])
    assert.equal(paths.canonical(path), null, path);
});

test("builders encode the id and round trip", () => {
  const path = paths.sandbox("a b");
  assert.equal(path, "/settings/daytona/sandboxes/a%20b");
  assert.equal(paths.canonical(path), path);
});
