import type { ComponentChildren } from "preact";
import { useDaytonaFrame } from "@/modules/daytona/hooks/useDaytonaFrame.ts";
import { useSandboxPresentation } from "@/modules/daytona/hooks/useSandboxPresentation.ts";
import {
  DAYTONA_OFF_NOTICE,
  TOUCH_TARGET,
} from "@/modules/daytona/constants/daytona.ts";
import type { DaytonaSection } from "@/modules/daytona/models/daytona.ts";
import { DaytonaNotice } from "@/modules/daytona/ui/DaytonaNotice.tsx";
import { Skeleton } from "@/core/ui/Skeleton.tsx";
import { SettingsNotice } from "@/core/ui/SettingsNotice.tsx";

/**
 * Wraps every Daytona page: status problems and the section tabs. The section
 * only mounts when it may show, so a screen the viewer cannot use fetches nothing.
 */
export function DaytonaFrame({
  section,
  children,
}: {
  section: DaytonaSection;
  children: ComponentChildren;
}) {
  const { view, loading, error, retry } = useDaytonaFrame(section);
  const { paths } = useSandboxPresentation();

  if (!view) {
    if (error)
      return (
        <DaytonaNotice
          tone="error"
          action={
            <button
              type="button"
              class="btn btn-secondary"
              onClick={() => void retry()}
            >
              Retry
            </button>
          }
        >
          Could not load the Daytona status. {error}
        </DaytonaNotice>
      );
    return (
      <div role="status" aria-label="Loading Daytona" class="space-y-2">
        <Skeleton class="h-9 w-2/3" />
        <Skeleton class="h-24 w-full" />
        <span class="sr-only">{loading ? "Loading Daytona…" : ""}</span>
      </div>
    );
  }

  return (
    <div class="space-y-3">
      {view.tabs.length > 0 && (
        <nav aria-label="Daytona sections" class="-mx-1 overflow-x-auto px-1">
          <ul class="flex w-max min-w-full gap-1 border-b border-line">
            {view.tabs.map((tab) => (
              <li key={tab.id}>
                <a
                  href={tab.href}
                  aria-current={tab.id === section ? "page" : undefined}
                  class={`inline-flex min-h-10 items-center border-b-2 px-3 text-[13px] ${
                    tab.id === section
                      ? "border-accent-blue text-ink-50"
                      : "border-transparent text-ink-300 hover:text-ink-100"
                  }`}
                >
                  {tab.label}
                </a>
              </li>
            ))}
          </ul>
        </nav>
      )}

      {view.unreachable && (
        <DaytonaNotice
          tone="warning"
          action={
            <button
              type="button"
              class={`btn btn-secondary ${TOUCH_TARGET}`}
              onClick={() => void retry()}
            >
              Retry
            </button>
          }
        >
          Daytona is not reachable. {view.unreachable}
        </DaytonaNotice>
      )}

      {view.offNotice && (
        <DaytonaNotice
          tone="info"
          action={
            view.canTurnOn ? (
              <a
                href={paths.connection}
                class={`btn btn-secondary ${TOUCH_TARGET}`}
              >
                Turn on in Connection
              </a>
            ) : undefined
          }
        >
          {DAYTONA_OFF_NOTICE}
        </DaytonaNotice>
      )}

      {view.access === "allowed" && children}
      {view.access === "denied" && (
        <SettingsNotice>{view.denied}</SettingsNotice>
      )}
      {view.access === "unavailable" && (
        <SettingsNotice>
          Daytona is not connected yet. Ask an administrator to connect it.
        </SettingsNotice>
      )}
      {view.access === "connect" && (
        <section class="space-y-3 rounded-card border border-line bg-surface p-5">
          <h2 class="text-[14.5px] font-semibold text-ink-50">
            Connect Remote to Daytona
          </h2>
          <p class="text-[13px] text-ink-300">
            Add a Daytona API address and key to run and manage cloud sandboxes
            from here.
          </p>
          <a href={paths.connection} class={`btn btn-primary ${TOUCH_TARGET}`}>
            Go to Connection
          </a>
        </section>
      )}
    </div>
  );
}
