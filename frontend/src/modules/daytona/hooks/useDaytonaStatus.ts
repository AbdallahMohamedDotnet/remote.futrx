import { useEffect } from "preact/hooks";
import { useStore } from "zustand";
import { daytonaStatus } from "@/modules/daytona/state/memory/daytonaStatus.ts";
import { daytonaVisibilityService } from "@/modules/daytona/services/daytonaVisibilityService.ts";
import type { DaytonaStatus } from "@/modules/daytona/models/daytona.ts";
import type { AvailabilityDecision } from "@/modules/daytona/models/daytonaViews.ts";

export interface DaytonaStatusView {
  status: DaytonaStatus | null;
  loading: boolean;
  error: string | null;
  refresh: () => Promise<void>;
}

/** The shared Daytona status: what the server says this user may see. */
export function useDaytonaStatus(): DaytonaStatusView {
  const { store, commands } = daytonaStatus;
  return {
    status: useStore(store, (state) => state.status),
    loading: useStore(store, (state) => state.loading),
    error: useStore(store, (state) => state.error),
    refresh: commands.reload,
  };
}

/**
 * Loads the status when Settings opens and again when the window regains
 * focus, and says whether the navigation entry belongs there.
 */
export function useDaytonaAvailability(tabOpen: boolean): AvailabilityDecision {
  const { commands } = daytonaStatus;
  const status = useStore(daytonaStatus.store, (state) => state.status);

  useEffect(() => {
    void commands.load();
    const onFocus = () => void commands.load();
    window.addEventListener("focus", onFocus);
    return () => window.removeEventListener("focus", onFocus);
  }, [commands]);

  return daytonaVisibilityService.availability(status, tabOpen);
}
