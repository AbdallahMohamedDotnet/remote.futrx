import { createStore } from "zustand/vanilla";
import type {
  DaytonaChatOptionsState,
  Patch,
} from "@/modules/daytona/models/daytonaState.ts";

export function createDaytonaChatOptionsStore() {
  return createStore<
    DaytonaChatOptionsState & Patch<DaytonaChatOptionsState>
  >()((set) => ({
    options: null,
    loading: false,
    error: null,
    patch: (partial) => set(partial),
  }));
}
