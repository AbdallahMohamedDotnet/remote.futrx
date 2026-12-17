import { createStore } from "zustand/vanilla";
import type {
  DaytonaConnectionState,
  Patch,
} from "@/modules/daytona/models/daytonaState.ts";

export function createDaytonaConnectionStore() {
  return createStore<DaytonaConnectionState & Patch<DaytonaConnectionState>>()(
    (set) => ({
      connection: null,
      limits: null,
      imageNames: null,
      loading: false,
      error: null,
      saving: null,
      errors: {},
      notice: null,
      test: null,
      activeRow: null,
      remainingSecrets: [],
      rowErrors: {},
      patch: (partial) => set(partial),
    }),
  );
}
