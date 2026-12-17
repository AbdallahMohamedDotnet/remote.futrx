import assert from "node:assert/strict";
import { test, vi } from "vitest";
import { useChatPreferences } from "@/modules/chat/hooks/useChatPreferences.ts";

const applyMeta = vi.fn();
const setChatSettings = vi.fn();

vi.mock("@/modules/chat/hooks/useChatMetaActions.ts", () => ({
  useChatMetaActions: () => ({ applyMeta }),
}));
vi.mock("@/modules/settings/hooks/useUserSettingsContext.ts", () => ({
  useUserSettingsContext: () => ({
    settings: { projectChat: { provider: "codex" } },
    setChatSettings,
  }),
}));

test("Daytona model and mode changes affect only the current chat", () => {
  const preferences = useChatPreferences({
    chat: {
      id: "chat",
      projectId: "project",
      title: "Chat",
      createdAt: 1,
      lastMessageAt: 1,
      provider: "codex",
      runLocation: "daytona",
    },
    loadedMeta: null,
    refreshMeta: async () => {},
  });
  preferences.changeAgent("codex", "personal", "new-model");
  preferences.changeMode("default");
  preferences.changeReasoningEffort("high");
  assert.deepEqual(applyMeta.mock.calls, [
    [{ model: "new-model", reasoningEffort: "", serviceTier: "" }],
    [{ mode: "default" }],
    [{ reasoningEffort: "high" }],
  ]);
  assert.equal(setChatSettings.mock.calls.length, 0);
});
