import type { ChatMessageBlock } from "@/modules/chat/models/chatMessage.ts";
import { AssistantMessage } from "@/modules/chat/ui/messages/AssistantMessage.tsx";
import { ErrorMessage } from "@/modules/chat/ui/messages/ErrorMessage.tsx";
import { SetupProgress } from "@/modules/chat/ui/messages/SetupProgress.tsx";
import { UserMessage } from "@/modules/chat/ui/messages/UserMessage.tsx";
import type { ChatInteractionResponder } from "@/modules/chat/models/chatInteraction.ts";

export function MessageBlock({
  block,
  hydratedPartIndex,
  streaming,
  working = false,
  chatId,
  cwd,
  onAnswerQuestion,
  onRespondInteraction,
  onRewind,
  streamingPresentation,
  startedAt,
  expandWork,
  onToggleWork,
}: {
  block: ChatMessageBlock;
  hydratedPartIndex?: number;
  streaming: boolean;
  /** The run is still going and this is the newest block. */
  working?: boolean;
  chatId?: string;
  cwd?: string;
  onAnswerQuestion?: (text: string) => boolean;
  onRespondInteraction?: ChatInteractionResponder;
  onRewind?: (t: number, text: string) => void;
  streamingPresentation: "blocks" | "tokens";
  startedAt?: number;
  expandWork?: boolean;
  onToggleWork?: () => void;
}) {
  if (block.type === "user") {
    return (
      <UserMessage
        text={block.text}
        t={block.t}
        userEmail={block.userEmail}
        chatId={chatId}
        cwd={cwd}
        onRewind={onRewind}
      />
    );
  }

  if (block.type === "setup") {
    return <SetupProgress block={block} working={working} />;
  }

  if (block.type === "error") {
    return <ErrorMessage message={block.message} t={block.t} />;
  }

  return (
    <AssistantMessage
      block={block}
      hydratedPartIndex={hydratedPartIndex}
      streaming={streaming}
      startedAt={startedAt}
      expandWork={expandWork}
      onToggleWork={onToggleWork}
      streamingPresentation={streamingPresentation}
      chatId={chatId}
      cwd={cwd}
      onAnswerQuestion={onAnswerQuestion}
      onRespondInteraction={onRespondInteraction}
    />
  );
}
