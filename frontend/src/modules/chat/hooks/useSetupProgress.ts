import { setupProgressService } from "@/modules/chat/services/setupProgressService.ts";
import type { SetupBlock } from "@/modules/chat/models/chatMessage.ts";

/** What a setup block shows, for a run that is or is not still going. */
export function useSetupProgress(block: SetupBlock, working: boolean) {
  return setupProgressService.view(block, working);
}
