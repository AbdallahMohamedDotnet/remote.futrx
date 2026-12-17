import type { ChatStatus } from "@/modules/chat/models/chat.ts";

export interface ThreadContent {
  status: ChatStatus;
  blockCount: number;
  hasOlder: boolean;
  hasNewer: boolean;
  error: string | null;
}

/** Whether the thread shows its empty state: loaded, and nothing in it. */
export const threadEmptyService = {
  isEmpty(thread: ThreadContent): boolean {
    return (
      thread.status === "ready" &&
      thread.blockCount === 0 &&
      !thread.hasOlder &&
      !thread.hasNewer &&
      !thread.error
    );
  },
};
