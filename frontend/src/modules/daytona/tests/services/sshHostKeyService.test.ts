import assert from "node:assert/strict";
import { test } from "vitest";
import { sshHostKeyService as service } from "@/modules/daytona/services/sshHostKeyService.ts";
import type { DaytonaSshHostKey } from "@/modules/daytona/models/daytona.ts";

const key = (
  host: string,
  status: DaytonaSshHostKey["status"],
  extra: Partial<DaytonaSshHostKey> = {},
): DaytonaSshHostKey => ({
  host,
  port: 2222,
  fingerprint: `SHA256:${host}`,
  status,
  ...extra,
});

test("changed keys come first, then pending, then confirmed, keeping server order", () => {
  const entries = service.entries([
    key("a", "confirmed"),
    key("b", "pending"),
    key("c", "changed"),
    key("d", "confirmed"),
    key("e", "pending"),
    key("f", "changed"),
  ]);
  assert.deepEqual(
    entries.map((entry) => entry.host),
    ["c", "f", "b", "e", "a", "d"],
  );
});

test("an entry shows its address, a status word and the previous fingerprint", () => {
  const [entry] = service.entries([
    key("ssh.app.daytona.io", "changed", { previousFingerprint: "SHA256:old" }),
  ]);
  assert.equal(entry.id, "ssh.app.daytona.io:2222");
  assert.equal(entry.address, "ssh.app.daytona.io:2222");
  assert.equal(entry.statusLabel, "Changed");
  assert.equal(entry.previousFingerprint, "SHA256:old");
  assert.deepEqual(
    service
      .entries([key("a", "pending"), key("b", "confirmed")])
      .map((item) => item.statusLabel),
    ["Not confirmed", "Confirmed"],
  );
});

test("an unknown status is never treated as confirmed", () => {
  const [entry] = service.entries([
    key("a", "trusted" as DaytonaSshHostKey["status"]),
  ]);
  assert.equal(entry.status, "pending");
});

test("a confirmation names exactly what the entry displayed", () => {
  const [entry] = service.entries([key("a", "pending")]);
  assert.deepEqual(service.confirmation(entry), {
    host: "a",
    port: 2222,
    fingerprint: "SHA256:a",
  });
});

test("only a changed key gets the danger dialog", () => {
  const [changed, pending] = service.entries([
    key("a", "changed"),
    key("b", "pending"),
  ]);
  assert.equal(service.dialog(changed).tone, "danger");
  assert.match(service.dialog(changed).lead, /intercepting/);
  assert.equal(service.dialog(pending).tone, "neutral");
  assert.equal(service.dialog(pending).confirmLabel, "Confirm this key");
});
