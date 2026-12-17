import assert from "node:assert/strict";
import { test } from "vitest";
import { modelKeyService as service } from "@/modules/daytona/services/modelKeyService.ts";

test("both providers always show, in a fixed order", () => {
  const rows = service.rows([
    { provider: "openai", keySet: true, keyHint: "9z8y", updatedAt: 5 },
  ]);
  assert.deepEqual(
    rows.map((row) => [row.provider, row.agent, row.summary]),
    [
      ["anthropic", "Claude Code", "Not set"],
      ["openai", "Codex", "The saved key ends in “9z8y”"],
    ],
  );
  assert.equal(rows[1].updatedAt, 5);
  assert.equal(service.rows([])[0].summary, "Not set");
});

test("a saved key without a hint, or an unset entry, is described honestly", () => {
  const rows = service.rows([
    { provider: "anthropic", keySet: true },
    { provider: "openai", keySet: false, keyHint: "old1" },
  ]);
  assert.equal(rows[0].summary, "A key is saved");
  assert.equal(rows[1].summary, "Not set");
  assert.equal(rows[1].keySet, false);
});

test("a typed key is trimmed and blanks cannot be saved", () => {
  assert.equal(service.prepare("  sk-123 \n"), "sk-123");
  assert.equal(service.prepare(""), null);
  assert.equal(service.prepare(" \t "), null);
});

test("removing names the agent, the history and the secret in Daytona", () => {
  const anthropic = service.removal("anthropic");
  assert.match(anthropic.title, /Anthropic/);
  assert.match(anthropic.message, /Claude Code stops working in Daytona/);
  assert.match(
    anthropic.message,
    /removes this key from its Daytona sandboxes and deletes it in Daytona/,
  );
  assert.match(
    anthropic.message,
    /stop working until a new key is saved, and keep their history/,
  );
  assert.match(anthropic.message, /valid at Anthropic until you revoke/);
  assert.match(service.removal("openai").message, /Codex stops working/);
});
