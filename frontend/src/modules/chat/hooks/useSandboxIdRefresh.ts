import { useEffect, useRef } from "preact/hooks";
import { setupProgressService } from "@/modules/chat/services/setupProgressService.ts";
import type { ChatMessageBlock } from "@/modules/chat/models/chatMessage.ts";

/**
 * A setup event can name the sandbox before the chat's own record does. Read
 * the record again once per sandbox, so its link appears without a reload.
 */
export function useSandboxIdRefresh({
  enabled,
  blocks,
  knownSandboxId,
  refreshMeta,
}: {
  enabled: boolean;
  blocks: ChatMessageBlock[];
  knownSandboxId?: string;
  refreshMeta: () => Promise<void>;
}) {
  const asked = useRef<string | null>(null);
  const named = enabled
    ? setupProgressService.latestSandboxId(blocks)
    : undefined;
  useEffect(() => {
    if (!named || knownSandboxId || asked.current === named) return;
    asked.current = named;
    void refreshMeta();
  }, [named, knownSandboxId, refreshMeta]);
}
