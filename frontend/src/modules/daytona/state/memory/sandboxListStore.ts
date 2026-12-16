import { createStore } from "zustand/vanilla";
import type {
  Patch,
  SandboxListState,
} from "@/modules/daytona/models/daytonaState.ts";

export function createSandboxListStore() {
  return createStore<SandboxListState & Patch<SandboxListState>>()((set) => ({
    scope: "mine",
    sandboxes: [],
    cursor: "",
    loaded: false,
    loading: false,
    loadingMore: false,
    error: null,
    pollStopped: false,
    patch: (partial) => set(partial),
  }));
}
