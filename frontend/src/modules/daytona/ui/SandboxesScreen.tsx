import { useState } from "preact/hooks";
import { useDaytonaStatus } from "@/modules/daytona/hooks/useDaytonaStatus.ts";
import { useSandboxList } from "@/modules/daytona/hooks/useSandboxList.ts";
import { useSandboxPresentation } from "@/modules/daytona/hooks/useSandboxPresentation.ts";
import { useSandboxRelations } from "@/modules/daytona/hooks/useSandboxRelations.ts";
import {
  INPUT_CLASS,
  TOUCH_TARGET,
} from "@/modules/daytona/constants/daytona.ts";
import { CreateSandboxDialog } from "@/modules/daytona/ui/CreateSandboxDialog.tsx";
import { DaytonaFrame } from "@/modules/daytona/ui/DaytonaFrame.tsx";
import { DaytonaNotice } from "@/modules/daytona/ui/DaytonaNotice.tsx";
import { SandboxRow } from "@/modules/daytona/ui/SandboxRow.tsx";
import { EmptyState } from "@/core/ui/EmptyState.tsx";
import { Loader, Plus } from "@/core/ui/icons.tsx";
import { Section } from "@/core/ui/Section.tsx";
import { Select } from "@/core/ui/Select.tsx";
import { Skeleton } from "@/core/ui/Skeleton.tsx";

const SCOPES = ["mine", "all"] as const;
const ARROW_STEPS: Record<string, number> = {
  ArrowRight: 1,
  ArrowDown: 1,
  ArrowLeft: -1,
  ArrowUp: -1,
};

function SandboxesPanel() {
  const { status } = useDaytonaStatus();
  const list = useSandboxList();
  const relations = useSandboxRelations();
  const { states } = useSandboxPresentation();
  const [creating, setCreating] = useState(false);
  const [announcement, setAnnouncement] = useState("");
  const can = status?.can;
  const showScope = Boolean(can?.viewAll || can?.manageAll);
  const canCreate = Boolean(can?.create && status?.enabled);
  // Radio pattern: the chosen option is the one tab stop, arrows move and choose.
  const onScopeKey = (event: KeyboardEvent) => {
    const step = ARROW_STEPS[event.key];
    if (!step) return;
    event.preventDefault();
    const next =
      SCOPES[
        (SCOPES.indexOf(list.scope) + step + SCOPES.length) % SCOPES.length
      ];
    list.setScope(next);
    (event.currentTarget as HTMLElement)
      .querySelectorAll<HTMLElement>('[role="radio"]')
      [SCOPES.indexOf(next)]?.focus();
  };
  const firstLoadFailed = Boolean(list.error) && !list.loaded;

  return (
    <>
      <Section
        title="Sandboxes"
        description="Cloud sandboxes you can open, start, stop and delete."
        wrapAction
        action={
          <div class="flex flex-wrap items-center justify-end gap-2">
            <button
              type="button"
              class={`btn btn-secondary ${TOUCH_TARGET}`}
              onClick={() => void list.refresh()}
              disabled={list.loading}
            >
              {list.loading && <Loader class="h-3.5 w-3.5 animate-spin" />}
              Refresh
            </button>
            {canCreate && (
              <button
                type="button"
                class={`btn btn-primary ${TOUCH_TARGET}`}
                onClick={() => setCreating(true)}
              >
                <Plus class="h-3.5 w-3.5" /> New sandbox
              </button>
            )}
          </div>
        }
        padded
      >
        <div class="flex flex-wrap items-center gap-2">
          {showScope && (
            <div
              role="radiogroup"
              aria-label="Whose sandboxes"
              class="segmented grid-cols-2"
              onKeyDown={onScopeKey}
            >
              {SCOPES.map((scope) => (
                <button
                  key={scope}
                  type="button"
                  role="radio"
                  aria-checked={list.scope === scope}
                  tabIndex={list.scope === scope ? 0 : -1}
                  class={`segmented-option px-3 ${TOUCH_TARGET}`}
                  onClick={() => list.scope !== scope && list.setScope(scope)}
                >
                  {scope === "mine" ? "Mine" : "All"}
                </button>
              ))}
            </div>
          )}
          <input
            type="search"
            value={list.filters.search}
            onInput={(event) =>
              list.setFilters({
                ...list.filters,
                search: event.currentTarget.value,
              })
            }
            aria-label="Search loaded sandboxes"
            placeholder="Search name, owner, image, project or id"
            class={`${INPUT_CLASS} min-w-0 flex-1 basis-56`}
          />
          <Select
            value={list.filters.state}
            ariaLabel="Filter by state"
            options={states.filterOptions()}
            onChange={(state) => list.setFilters({ ...list.filters, state })}
            wrapperClass="w-44"
          />
        </div>

        {list.filtering && list.hasMore && (
          <p class="text-[12.5px] text-ink-300">
            Only the {list.sandboxes.length} loaded sandboxes are searched. Load
            more to search the rest.
          </p>
        )}

        {list.error && (
          <DaytonaNotice
            tone="error"
            action={
              firstLoadFailed ? (
                <button
                  type="button"
                  class={`btn btn-secondary ${TOUCH_TARGET}`}
                  onClick={() => void list.refresh()}
                >
                  Retry
                </button>
              ) : undefined
            }
          >
            {list.error}
          </DaytonaNotice>
        )}

        {list.pollStopped && (
          <DaytonaNotice
            tone="warning"
            action={
              <button
                type="button"
                class={`btn btn-secondary ${TOUCH_TARGET}`}
                onClick={list.resumePolling}
              >
                Retry
              </button>
            }
          >
            Live updates stopped. States shown may be out of date.
          </DaytonaNotice>
        )}

        {!list.loaded && list.loading && (
          <div role="status" aria-label="Loading sandboxes" class="space-y-2">
            <Skeleton class="h-16 w-full" />
            <Skeleton class="h-16 w-full" />
            <Skeleton class="h-16 w-full" />
          </div>
        )}

        {list.loaded && list.sandboxes.length === 0 && (
          <EmptyState text="No sandboxes yet." />
        )}

        {list.loaded &&
          list.sandboxes.length > 0 &&
          list.visible.length === 0 && (
            <div class="space-y-2">
              <EmptyState text="No sandboxes match." />
              <button
                type="button"
                class={`btn btn-secondary ${TOUCH_TARGET}`}
                onClick={list.clearFilters}
              >
                Clear filters
              </button>
            </div>
          )}

        {list.visible.length > 0 && (
          <ul class="overflow-hidden rounded-md border border-line">
            {list.visible.map((sandbox) => (
              <SandboxRow
                key={sandbox.id}
                sandbox={sandbox}
                relations={relations}
              />
            ))}
          </ul>
        )}

        {list.hasMore && (
          <button
            type="button"
            class={`btn btn-secondary ${TOUCH_TARGET}`}
            disabled={list.loadingMore}
            onClick={() => void list.loadMore()}
          >
            {list.loadingMore && <Loader class="h-3.5 w-3.5 animate-spin" />}
            Load more
          </button>
        )}

        <div role="status" aria-live="polite" class="sr-only">
          {announcement}
        </div>
      </Section>

      {creating && (
        <CreateSandboxDialog
          onClose={() => setCreating(false)}
          onCreated={(sandbox) => {
            list.add(sandbox);
            setAnnouncement(`Sandbox ${sandbox.name} created.`);
            setCreating(false);
          }}
          onUnconfirmedClose={() => void list.refresh()}
        />
      )}
    </>
  );
}

export function SandboxesScreen() {
  return (
    <DaytonaFrame section="sandboxes">
      <SandboxesPanel />
    </DaytonaFrame>
  );
}
