import assert from "node:assert/strict";
import { test, vi } from "vitest";
import { useChatDeleteNote } from "@/modules/chat/hooks/useChatDeleteNote.ts";
import { chatService } from "@/modules/chat/services/chatService.ts";

vi.mock("@/modules/chat/services/chatService.ts", () => ({
  chatService: { fetch: vi.fn() },
}));

test("only a Daytona row awaiting a sandbox id needs fresh metadata", async () => {
  const note = useChatDeleteNote();
  const chat = { id: "id", title: "Chat", createdAt: 1, lastMessageAt: 1 };
  const pending = { ...chat, runLocation: "daytona" as const };
  const ready = { ...pending, sandboxId: "sb" };
  const fetch = vi.mocked(chatService.fetch);
  assert.equal(await note(chat), null);
  assert.match((await note(ready))!, /may keep costing money/);
  assert.equal(fetch.mock.calls.length, 0);
  fetch.mockResolvedValueOnce(ready).mockResolvedValueOnce(pending);
  assert.equal(await note(pending), await note(ready));
  assert.equal(await note(pending), null);
  assert.deepEqual(fetch.mock.calls, [["id"], ["id"]]);
});
