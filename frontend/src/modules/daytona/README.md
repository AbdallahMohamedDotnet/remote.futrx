# daytona

Daytona cloud sandboxes under Settings → Daytona: the sandbox list and detail pages, the create dialog, images, usage, and the connection and limits form.

## State

- [`daytonaStatus.ts`](state/memory/daytonaStatus.ts) is the one shared status (configured, enabled, reachable and what the user may do). Settings loads it when it opens and on window focus; it is a hint for what to show, and the server decides every request.
- [`sandboxList.ts`](state/memory/sandboxList.ts) and [`sandboxDetail.ts`](state/memory/sandboxDetail.ts) build a store and command controller for a mounted screen. Controllers drop responses from an older scope, refresh or sandbox id, and poll sandboxes that are changing state every three seconds.
- [`sandboxCreate.ts`](state/memory/sandboxCreate.ts) sends a create request under one idempotency key per distinct request, so a retry after a lost answer cannot create a second sandbox.
- [`daytonaConnection.ts`](state/memory/daytonaConnection.ts) holds the saved connection and limits. Form drafts stay in the hook, and the API key is never stored.
- Nothing persists in the browser; the server owns all data.

## Interfaces

- Screens: [`SandboxesScreen`](ui/SandboxesScreen.tsx), [`SandboxDetail`](ui/SandboxDetail.tsx), [`ImagesScreen`](ui/ImagesScreen.tsx), [`UsageScreen`](ui/UsageScreen.tsx), [`ConnectionScreen`](ui/ConnectionScreen.tsx). Each renders inside [`DaytonaFrame`](ui/DaytonaFrame.tsx).
- Pages live in `src/pages/settings/daytona/`. Addresses come from `daytonaPathService` in core.
- [`useDaytonaAvailability`](hooks/useDaytonaStatus.ts) decides whether the Settings entry shows.
- [`daytonaApi.ts`](transport/http/daytonaApi.ts) is the HTTP client.

[User documentation](../../../../docs/02-user-guide/10-global-settings-users-providers.md#daytona-sandboxes).

See [Frontend guardrails](../../../../.development/guardrails/frontend/README.md) for layer rules.
