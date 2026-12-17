import { ComposerSkeleton } from "@/modules/chat/ui/composer/ComposerSkeleton.tsx";
import { MessageSkeleton } from "@/modules/chat/ui/messages/MessageSkeleton.tsx";
import type { HandoffCompaction } from "@/modules/chat/models/chat.ts";
import type { ChatInteractionResponder } from "@/modules/chat/models/chatInteraction.ts";
import type { ComponentChildren, RefObject } from "preact";
import { useMemo } from "preact/hooks";
import { THREAD_STARTER_SETS } from "@/modules/chat/constants/chat.ts";
import type { ChatMeta, ChatStatus } from "@/modules/chat/models/chat.ts";
import type {
  ChatMessageBlock,
  HydratedTextPart,
} from "@/modules/chat/models/chatMessage.ts";
import type { ChatFind } from "@/modules/chat/hooks/useChatFind.ts";
import {
  ChatComposer,
  type ChatComposerProps,
} from "@/modules/chat/ui/composer/ChatComposer.tsx";
import { ChatFindBar } from "@/modules/chat/ui/find/ChatFindBar.tsx";
import { JumpToLatestButton } from "@/modules/chat/ui/messages/JumpToLatestButton.tsx";
import { MessageList } from "@/modules/chat/ui/messages/MessageList.tsx";
import { ThreadHeader } from "@/modules/chat/ui/header/ThreadHeader.tsx";
import { ThreadEmptyState } from "@/modules/chat/ui/messages/ThreadEmptyState.tsx";
import { StarterPrompts } from "@/modules/chat/ui/messages/StarterPrompts.tsx";
import { useThreadEmpty } from "@/modules/chat/hooks/useThreadEmpty.ts";
import { useRunLocation } from "@/modules/chat/hooks/useRunLocation.ts";
import type { ProjectStatus } from "@/modules/projects/models/project.ts";

export function ChatThread({
  chat,
  find,
  blocks,
  hydratedTextPart,
  hasOlder,
  loadingOlder,
  status,
  locallyStartedTurn,
  handoff,
  error,
  composer,
  showJump,
  scrollRef,
  contentRef,
  bottomRef,
  onHamburger,
  onScroll,
  onJumpToBottom,
  onAnswerQuestion,
  onRespondInteraction,
  onLoadOlder,
  hasNewer,
  loadingNewer,
  onLoadNewer,
  revealT,
  onRewind,
  actions,
  projectName,
  projectStatus,
  streamingPresentation,
  onToggleWork,
  onPickStarter,
  runLocation,
  startPanel,
}: {
  chat: ChatMeta;
  find: ChatFind;
  blocks: ChatMessageBlock[];
  hydratedTextPart?: HydratedTextPart | null;
  hasOlder: boolean;
  loadingOlder: boolean;
  status: ChatStatus;
  locallyStartedTurn: boolean;
  handoff: HandoffCompaction | null;
  error: string | null;
  composer: ChatComposerProps;
  showJump: boolean;
  scrollRef: RefObject<HTMLDivElement>;
  contentRef: RefObject<HTMLDivElement>;
  bottomRef: RefObject<HTMLDivElement>;
  onHamburger: () => void;
  onScroll: () => void;
  onJumpToBottom: () => void;
  onAnswerQuestion: (text: string) => boolean;
  onRespondInteraction?: ChatInteractionResponder;
  onLoadOlder: () => Promise<void>;
  /** A window of older messages is shown, with newer ones not loaded. */
  hasNewer: boolean;
  loadingNewer: boolean;
  onLoadNewer: () => Promise<void>;
  /** Event time whose message must stay rendered, for find's jumps. */
  revealT: number | null;
  onRewind: (t: number, text: string) => void;
  /** Workspace controls. Rendered in the header on desktop and in the toolbar
   *  strip below it on mobile — only ever one of the two is visible. */
  actions: ComponentChildren;
  projectName?: string;
  projectStatus?: ProjectStatus;
  streamingPresentation: "blocks" | "tokens";
  /** Holds the thread's scroll position while a work log opens or closes. */
  onToggleWork: () => void;
  onPickStarter: (prompt: string) => void;
  /** The "Run in" choice, laid over the foot of the empty thread. */
  runLocation?: ComponentChildren;
  /** Stands in for the starters while it is shown. */
  startPanel?: ComponentChildren;
}) {
  const { daytona } = useRunLocation(chat);
  const empty = useThreadEmpty({
    status,
    blockCount: blocks.length,
    hasOlder,
    hasNewer,
    error,
  });

  const starters = useMemo(() => {
    const sets = THREAD_STARTER_SETS;
    return sets[Math.floor(Math.random() * sets.length)];
  }, [chat.id]);

  return (
    <div
      class="codex-thread flex-1 h-full flex min-h-0 overflow-hidden bg-canvas"
      data-empty={empty ? "true" : "false"}
    >
      <div class="flex min-w-0 flex-1 flex-col">
        <ThreadHeader
          find={find}
          chat={chat}
          projectName={projectName}
          projectStatus={projectStatus}
          actions={actions}
          onHamburger={onHamburger}
        />
        {actions && (
          <div class="workspace-action-toolbar relative z-30 flex flex-none justify-end border-b border-line px-2.5 py-1.5 md:hidden">
            {actions}
          </div>
        )}

        <div class="thread-stage-body relative">
          <MessageList
            status={status}
            locallyStartedTurn={locallyStartedTurn}
            handoff={handoff}
            streamingPresentation={streamingPresentation}
            blocks={blocks}
            hydratedTextPart={hydratedTextPart}
            hasOlder={hasOlder}
            loadingOlder={loadingOlder}
            error={error}
            chatId={chat.id}
            cwd={chat.cwd}
            scrollRef={scrollRef}
            contentRef={contentRef}
            bottomRef={bottomRef}
            onScroll={onScroll}
            onAnswerQuestion={onAnswerQuestion}
            onRespondInteraction={onRespondInteraction}
            onLoadOlder={onLoadOlder}
            hasNewer={hasNewer}
            loadingNewer={loadingNewer}
            onLoadNewer={onLoadNewer}
            revealT={revealT}
            onRewind={onRewind}
            expandWork={find.open}
            onToggleWork={onToggleWork}
          />
          {status === "loading" && blocks.length === 0 && <MessageSkeleton />}
          {empty && (
            <div
              class={`absolute inset-0 flex flex-col overflow-y-auto py-4${
                runLocation ? " [@media(max-height:640px)]:pb-14" : ""
              }`}
            >
              <div class="my-auto w-full flex-none">
                {!startPanel && <ThreadEmptyState daytona={daytona} />}
                {startPanel ??
                  (!composer.text && (
                    <StarterPrompts
                      starters={starters}
                      onPick={onPickStarter}
                    />
                  ))}
              </div>
            </div>
          )}

          {!empty && <div class="scroll-edge-top" aria-hidden="true" />}
          {!empty && !showJump && (
            <div class="scroll-edge-bottom" aria-hidden="true" />
          )}
          <ChatFindBar find={find} />
          {showJump && (
            <JumpToLatestButton
              running={status === "streaming"}
              onClick={onJumpToBottom}
            />
          )}
        </div>

        {empty && runLocation && (
          // Over the foot of the thread, taking no room, until the panel
          // needs the whole width: then it is a row of its own, so nothing
          // sits under it. It is the same element either way, so focus stays.
          <div
            class={
              startPanel
                ? "relative flex-none"
                : "pointer-events-none relative z-10 h-0 flex-none"
            }
          >
            <div class={startPanel ? "" : "absolute inset-x-0 bottom-0"}>
              {runLocation}
            </div>
          </div>
        )}

        {status === "loading" ? (
          <ComposerSkeleton />
        ) : (
          <ChatComposer {...composer} />
        )}
      </div>
    </div>
  );
}
