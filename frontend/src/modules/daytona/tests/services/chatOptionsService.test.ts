import assert from "node:assert/strict";
import { test } from "vitest";
import { chatOptionsService as service } from "@/modules/daytona/services/chatOptionsService.ts";
import type { DaytonaChatOptions } from "@/modules/daytona/models/daytona.ts";

const options = (
  providers: DaytonaChatOptions["providers"],
  overrides: Partial<DaytonaChatOptions> = {},
): DaytonaChatOptions => ({
  available: true,
  providers,
  repository: {
    origin: "https://git.example/r.git",
    branch: "main",
    commit: "0123456789abcdef",
    dirty: false,
    unpushed: false,
  },
  sendsProjectSecrets: false,
  ...overrides,
});

const both = options([
  { id: "claude", available: true },
  { id: "codex", available: true },
]);

test("the agent is the one chosen, else the saved one, else the first usable", () => {
  assert.equal(service.effectiveProvider(both, "claude", "codex"), "claude");
  assert.equal(service.effectiveProvider(both, null, "codex"), "codex");
  assert.equal(service.effectiveProvider(both, null, "kimi"), "claude");
  const onlyCodex = options([
    { id: "claude", available: false, reason: "No key" },
    { id: "codex", available: true },
  ]);
  assert.equal(
    service.effectiveProvider(onlyCodex, "claude", "claude"),
    "codex",
  );
  assert.equal(
    service.effectiveProvider(
      options([{ id: "claude", available: false }]),
      null,
      "claude",
    ),
    null,
  );
});

test("agents split into those that can run and those that cannot", () => {
  const mixed = options([
    { id: "claude", available: false, reason: "No key" },
    { id: "codex", available: true },
  ]);
  assert.deepEqual(
    service.available(mixed).map((p) => p.id),
    ["codex"],
  );
  assert.deepEqual(
    service.unavailable(mixed).map((p) => p.reason),
    ["No key"],
  );
});

test("the key sentence names the provider's key, and stays generic when unknown", () => {
  assert.match(
    service.keySentence("claude"),
    /^Runs on the shared Anthropic key an administrator saved\./,
  );
  assert.match(service.keySentence("codex"), /shared OpenAI key/);
  assert.equal(
    service.keySentence("kimi"),
    "Runs on the shared key an administrator saved. Everything this chat uses is charged to that key.",
  );
  assert.match(service.keySentence(null), /shared key/);
});

test("secrets wording follows what the server will send", () => {
  assert.match(
    service.secretsSentence(true),
    /secrets are sent to the sandbox/,
  );
  assert.equal(
    service.secretsSentence(false),
    "This project's secrets are not sent.",
  );
});

test("the warning names exactly what the sandbox will not have", () => {
  const repo = both.repository;
  assert.equal(service.repositoryNotice(repo), null);
  const dirty = service.repositoryNotice({ ...repo, dirty: true });
  assert.equal(dirty?.tone, "warning");
  assert.match(dirty?.text ?? "", /changes that are not committed\./);
  assert.doesNotMatch(dirty?.text ?? "", /not pushed/);
  const unpushed = service.repositoryNotice({ ...repo, unpushed: true });
  assert.match(unpushed?.text ?? "", /commits that are not pushed\./);
  const both2 = service.repositoryNotice({
    ...repo,
    dirty: true,
    unpushed: true,
  });
  assert.match(
    both2?.text ?? "",
    /changes that are not committed and commits that are not pushed\. The sandbox starts from pushed code, so it will not have them\. Commit and push first if the agent needs them\./,
  );
  assert.deepEqual(
    service.repositoryNotice({ ...repo, problem: "No remote." }),
    {
      tone: "error",
      text: "No remote.",
    },
  );
});

test("Start is blocked by an unavailable Daytona, no agent or a repository problem", () => {
  assert.equal(service.startBlock(both, "claude"), null);
  assert.equal(
    service.startBlock(
      options([], { available: false, reason: "Daytona is off." }),
      null,
    ),
    "Daytona is off.",
  );
  assert.ok(service.startBlock(options([], { available: false }), null));
  assert.equal(service.startBlock(both, null), "No agent can run in Daytona.");
  const problem = options(both.providers, {
    repository: { ...both.repository, problem: "Cannot clone." },
  });
  assert.equal(service.startBlock(problem, "claude"), "Cannot clone.");
});

test("a commit shows its first seven characters", () => {
  assert.equal(service.shortCommit("0123456789abcdef"), "0123456");
});
