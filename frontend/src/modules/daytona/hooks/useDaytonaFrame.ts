import { daytonaVisibilityService } from "@/modules/daytona/services/daytonaVisibilityService.ts";
import { useDaytonaStatus } from "@/modules/daytona/hooks/useDaytonaStatus.ts";
import type { DaytonaSection } from "@/modules/daytona/models/daytona.ts";
import type { FrameView } from "@/modules/daytona/models/daytonaViews.ts";

export interface DaytonaFrameState {
  /** Null until the status is known. */
  view: FrameView | null;
  loading: boolean;
  /** Set when the status could not be loaded and none is known. */
  error: string | null;
  retry: () => Promise<void>;
}

/** What surrounds a section: tabs, notices, and whether its content may show. */
export function useDaytonaFrame(section: DaytonaSection): DaytonaFrameState {
  const { status, loading, error, refresh } = useDaytonaStatus();
  return {
    view: status ? daytonaVisibilityService.frame(status, section) : null,
    loading,
    error: status ? null : error,
    retry: refresh,
  };
}
