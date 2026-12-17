import type { ChatMeta } from "@/modules/chat/models/chat.ts";
import { chatService } from "@/modules/chat/services/chatService.ts";
import { runLocationService } from "@/modules/chat/services/runLocationService.ts";

export function useChatDeleteNote() {
  return async (chat: ChatMeta) => {
    if (!runLocationService.rules(chat).daytona || chat.sandboxId)
      return runLocationService.deleteNote(chat);

    // Setup may have finished before the sidebar received the sandbox id.
    const current = await chatService.fetch(chat.id).catch(() => chat);
    return runLocationService.deleteNote(current);
  };
}
