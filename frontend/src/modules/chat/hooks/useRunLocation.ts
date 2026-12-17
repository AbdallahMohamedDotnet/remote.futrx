import { runLocationService } from "@/modules/chat/services/runLocationService.ts";
import type { RunLocationRules } from "@/modules/chat/services/runLocationService.ts";
import type { ChatMeta } from "@/modules/chat/models/chat.ts";

/** What this chat may use, given where its agent runs. */
export function useRunLocation(
  chat: Pick<ChatMeta, "runLocation" | "sandboxId">,
): RunLocationRules {
  return runLocationService.rules(chat);
}
