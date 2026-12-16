import { createStore } from "zustand/vanilla";
import type {
  Patch,
  SandboxDetailState,
} from "@/modules/daytona/models/daytonaState.ts";

export function createSandboxDetailStore() {
  return createStore<SandboxDetailState & Patch<SandboxDetailState>>()(
    (set) => ({
      sandbox: null,
      loading: false,
      error: null,
      notFound: false,
      pending: null,
      actionError: null,
      pollStopped: false,
      patch: (partial) => set(partial),
    }),
  );
}
