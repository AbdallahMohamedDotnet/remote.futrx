import { threadEmptyService } from "@/modules/chat/services/threadEmptyService.ts";
import type { ThreadContent } from "@/modules/chat/services/threadEmptyService.ts";

/** Whether the thread shows its empty state. */
export function useThreadEmpty(thread: ThreadContent): boolean {
  return threadEmptyService.isEmpty(thread);
}
