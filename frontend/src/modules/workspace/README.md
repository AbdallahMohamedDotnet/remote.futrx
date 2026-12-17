# workspace

The workspace shell around chats: the sidebar, command palette, search, navigation between chats and settings, and the live project and chat list from the workspace WebSocket.

## State

[`WorkspaceContext.tsx`](state/memory/WorkspaceContext.tsx) composes the live workspace state and commands. [`workspaceStore.ts`](state/memory/workspaceStore.ts) holds project and chat summaries from the [workspace socket](transport/socket/workspaceApi.ts). Search surfaces have their own stores, and the URL selects the active chat or settings page.

## Interfaces

Use [`useWorkspaceContext`](hooks/useWorkspaceContext.ts) for navigation and workspace commands. [`WorkspaceLayout.tsx`](ui/layout/WorkspaceLayout.tsx) renders the sidebar and command palette around the route screens.

[`DaytonaChatStarter`](state/memory/daytonaChatStarter.ts) backs `createDaytonaChat`: it creates the Daytona chat, moves the draft, opens it and then asks the server to remove the empty chat with `onlyIfEmpty`. It does that only for chats this tab created and ignores a refusal. A second call while one is running returns the same chat.

[User documentation](../../../../docs/02-user-guide/02-projects-and-sidebar.md).

See [Frontend guardrails](../../../../.development/guardrails/frontend/README.md) for layer rules.
