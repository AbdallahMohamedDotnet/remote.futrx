import assert from "node:assert/strict";
import { test } from "vitest";
import { sandboxListService as list } from "@/modules/daytona/services/sandboxListService.ts";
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

const rows = [
  sandbox({ id: "a1", name: "alpha", ownerEmail: "ann@x.io", image: "node" }),
  sandbox({ id: "b2", name: "beta", state: "pausing", projectId: "p1" }),
  sandbox({ id: "c3", name: "gamma", state: "weird" }),
];
const projectName = (item: { projectId?: string }) =>
  item.projectId ? "Website" : "";

test("search covers name, owner, image, project and id; the filter covers state groups", () => {
  const find = (search: string, state = "all") =>
    list.visible(rows, { search, state }, projectName).map((item) => item.id);
  assert.deepEqual(find("ALPHA"), ["a1"]);
  assert.deepEqual(find("ann@"), ["a1"]);
  assert.deepEqual(find("node"), ["a1"]);
  assert.deepEqual(find("website"), ["b2"]);
  assert.deepEqual(find("c3"), ["c3"]);
  assert.deepEqual(find("", "paused"), ["b2"]);
  assert.deepEqual(find("", "unknown"), ["c3"]);
  assert.equal(list.isFiltering({ search: " ", state: "all" }), false);
  assert.equal(list.isFiltering({ search: "", state: "error" }), true);
});

test("append keeps one row per id and prepend replaces a loaded copy", () => {
  const next = list.append(rows, [
    sandbox({ id: "b2", name: "beta-renamed" }),
    sandbox({ id: "d4" }),
    sandbox({ id: "d4" }),
  ]);
  assert.deepEqual(
    next.map((item) => item.id),
    ["a1", "b2", "c3", "d4"],
  );
  assert.equal(next[1].name, "beta-renamed");
  const top = list.prepend(rows, sandbox({ id: "c3", name: "new" }));
  assert.deepEqual(
    top.map((item) => item.id),
    ["c3", "a1", "b2"],
  );
});

test("transitional ids are the rows still changing", () => {
  assert.deepEqual(list.transitionalIds(rows), ["b2"]);
});
