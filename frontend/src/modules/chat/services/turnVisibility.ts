import type {
  ChatStatus,
  HandoffCompaction,
} from "@/modules/chat/models/chat.ts";
import type {
  AssistantMessageBlock,
  ChatMessageBlock,
} from "@/modules/chat/models/chatMessage.ts";

export function showTerminalTurnStatus(status: string): boolean {
  return status === "failed";
}

export function hasVisibleAssistantContent(
  block: AssistantMessageBlock,
): boolean {
  return block.parts.some(
    (part) =>
      part.kind !== "turn-status" || showTerminalTurnStatus(part.status),
  );
}

export function showTurnActivity(
  status: ChatStatus,
  blocks: ChatMessageBlock[],
  locallyStartedTurn: boolean,
  handoff: HandoffCompaction | null = null,
): boolean {
  if (status !== "streaming") return false;
  if (handoff || locallyStartedTurn) return true;
  const last = blocks.at(-1);
  if (!last || last.type === "user") return true;
  // While the sandbox is being prepared its own block says so; once it is
  // ready the agent is about to answer, so the run card returns.
  if (last.type === "setup") return last.steps.some((s) => s.step === "ready");
  if (last.type !== "assistant" || last.isComplete) return false;
  return last.parts.at(-1)?.kind !== "thinking";
}

/** When the prompt a block answers was sent, looking past setup blocks. */
export function promptTimeBefore(
  blocks: ChatMessageBlock[],
  index: number,
): number | undefined {
  let previous = index - 1;
  while (blocks[previous]?.type === "setup") previous--;
  const block = blocks[previous];
  return block?.type === "user" ? block.t : undefined;
}
