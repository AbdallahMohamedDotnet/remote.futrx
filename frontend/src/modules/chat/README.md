# chat

Everything inside a chat: the composer, transcript, tool calls, approvals, find-in-chat, and the files, history, browser, and application drawers. Follows a running chat over its WebSocket.

## State

[`useChat`](hooks/useChat.ts) owns the active transcript lifecycle. It loads persisted events over HTTP and follows live events through [`chatStream.ts`](transport/socket/chatStream.ts). [`composerSessionStore.ts`](state/persistent/composerSessionStore.ts) keeps drafts and queued prompts per chat for the current browser tab.

## Interfaces

The chat page renders [`ChatContainer`](ui/ChatContainer.tsx). [`useChatFind`](hooks/useChatFind.ts) drives in-chat search and [`chatTranscriptApi.ts`](transport/http/chatTranscriptApi.ts) serves transcript and search requests.

The empty project chat offers a "Run in" choice from the daytona module. [`useDaytonaChatChoice`](../daytona/hooks/useDaytonaChatChoice.ts) is called in `ChatContainer` and sets `sendBlockedReason` on the composer while Daytona is chosen: the draft stays, and [`handleSend`](hooks/useChatComposerController.ts) and the send button do nothing. [`useThreadEmpty`](hooks/useThreadEmpty.ts) is the one definition of an empty thread. [`moveDraft`](state/persistent/composerSessionStore.ts) carries the typed text to the chat that replaces it, and [`createDaytonaChatInput`](services/createChatInput.ts) builds the payload from the saved project preferences without changing them.

A chat with `runLocation === "daytona"` follows [`runLocationService`](services/runLocationService.ts), the one table of what it may use: no application drawers, surfaces or composer actions, no skills, no attachments or uploads, one provider with no account choice, no write to the saved chat settings, no links to this server's project files (a [`WorkspaceFilesScope`](../../core/providers/WorkspaceFilesScope.tsx) turns them into text) and no fork. [`ThreadHeader`](ui/header/ThreadHeader.tsx) shows a [`DaytonaMarker`](ui/header/DaytonaMarker.tsx). Setup events (`system` / `daytona_setup`) fold into one `setup` block in [`chatMessageBlockBuilder`](services/chatMessageBlockBuilder.ts), drawn by [`SetupProgress`](ui/messages/SetupProgress.tsx); the block spins only while it is the newest block of a running turn. A setup event that names a sandbox the chat record lacks makes `useSandboxIdRefresh` read the record again.

[User documentation](../../../../docs/02-user-guide/03-chat-and-agent-controls.md).

See [Frontend guardrails](../../../../.development/guardrails/frontend/README.md) for layer rules.

Rewind and compaction keep the same provider and sandbox. The chat record owns the sandbox link even when rewind removes every setup event.
