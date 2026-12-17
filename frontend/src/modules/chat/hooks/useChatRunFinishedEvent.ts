import { useEffect, useRef } from "preact/hooks";
import { extensionEventService } from "@/core/state/memory/extensionEvents.ts";
import { EXTENSION_EVENTS } from "@/modules/applications/constants/extensions.ts";
import type { ChatStatus } from "@/modules/chat/models/chat.ts";
import {
  chatRunFinished,
  type ChatRunSnapshot,
} from "@/modules/chat/services/chatRunTransition.ts";

// Announces `chat.run.finished` to applications when the open chat's agent run
// stops streaming, so an extension can re-check the workspace the run may have
// changed without polling.
export function useChatRunFinishedEvent({
  chatId,
  projectId,
  cwd,
  status,
  enabled = true,
}: {
  chatId: string;
  projectId?: string;
  cwd?: string;
  status: ChatStatus;
  /** False for a chat that runs where this server cannot see its files. */
  enabled?: boolean;
}) {
  const previousRef = useRef<ChatRunSnapshot | null>(null);

  useEffect(() => {
    const next = { chatId, status };
    const finished = chatRunFinished(previousRef.current, next);
    previousRef.current = next;
    if (!finished || !enabled) return;
    extensionEventService.emit(EXTENSION_EVENTS.chatRunFinished, {
      chatId,
      ...(projectId ? { projectId } : {}),
      ...(cwd ? { cwd } : {}),
    });
  }, [chatId, projectId, cwd, status]);
}
