import assert from "node:assert/strict";
import { test } from "vitest";
import { sandboxFormatService as format } from "@/modules/daytona/services/sandboxFormatService.ts";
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

test("sizes show at most one decimal and no trailing zero", () => {
  assert.equal(
    format.size({ cpu: 2, memoryGiB: 4, diskGiB: 10 }),
    "2 CPU · 4 GiB · 10 GiB disk",
  );
  assert.equal(
    format.size({ cpu: 0.5, memoryGiB: 1.25, diskGiB: 10.04 }),
    "0.5 CPU · 1.3 GiB · 10 GiB disk",
  );
});

test("owner wording", () => {
  assert.equal(format.owner(sandbox({ owned: true })), "You");
  assert.equal(
    format.owner(sandbox({ owned: false, ownerEmail: "a@b.c" })),
    "a@b.c",
  );
  assert.equal(
    format.owner(sandbox({ owned: false, managed: false })),
    "Not created by Remote",
  );
  assert.equal(format.owner(sandbox({ owned: false })), "Unknown owner");
});

test("projects and chats fall back to short ids", () => {
  assert.equal(
    format.project("abcdefghij", [{ id: "abcdefghij", name: "Web" }]).name,
    "Web",
  );
  assert.equal(format.project("abcdefghij", []).name, "Project abcdefgh");
  assert.deepEqual(format.chat("1234567890", []), {
    label: "Chat 12345678",
    known: false,
  });
  assert.deepEqual(format.chat("1", [{ id: "1", title: "Fix" }]), {
    label: "Fix",
    known: true,
  });
});

test("times are milliseconds and a missing one is not 1970", () => {
  const now = 1_700_000_100_000;
  assert.equal(format.time(now - 90_000, now).text, "1m ago");
  assert.deepEqual(format.time(undefined, now), { text: "Unknown", full: "" });
  assert.equal(format.dateTime(0), "");
  assert.equal(format.money(12345).replace(/\s/g, ""), "$123.45");
});
