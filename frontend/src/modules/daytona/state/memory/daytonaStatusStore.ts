import { createStore } from "zustand/vanilla";
import type {
  DaytonaStatusState,
  Patch,
} from "@/modules/daytona/models/daytonaState.ts";

export function createDaytonaStatusStore() {
  return createStore<DaytonaStatusState & Patch<DaytonaStatusState>>()(
    (set) => ({
      status: null,
      loading: false,
      error: null,
      patch: (partial) => set(partial),
    }),
  );
}
