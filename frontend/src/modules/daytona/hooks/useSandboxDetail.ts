import { useEffect, useState } from "preact/hooks";
import { useLocation } from "preact-iso";
import { useStore } from "zustand";
import { daytonaPathService } from "@/core/services/daytonaPathService.ts";
import { SANDBOX_POLL_INTERVAL_MS } from "@/modules/daytona/constants/daytona.ts";
import type {
  Sandbox,
  SandboxAction,
} from "@/modules/daytona/models/daytona.ts";
import type { DeleteResult } from "@/modules/daytona/models/daytonaViews.ts";
import { createSandboxDetail } from "@/modules/daytona/state/memory/sandboxDetail.ts";
import { sandboxActionService } from "@/modules/daytona/services/sandboxActionService.ts";
import { sandboxStateService } from "@/modules/daytona/services/sandboxStateService.ts";
import { useDaytonaStatus } from "@/modules/daytona/hooks/useDaytonaStatus.ts";
import { usePoller } from "@/modules/daytona/hooks/usePoller.ts";

export interface SandboxDetailView {
  sandbox: Sandbox | null;
  actions: SandboxAction[];
  loading: boolean;
  error: string | null;
  notFound: boolean;
  pending: SandboxAction | null;
  actionError: string | null;
  pollStopped: boolean;
  retry: () => Promise<void>;
  run: (action: Exclude<SandboxAction, "delete">) => Promise<void>;
  /** Deletes the sandbox and leaves for the list once it is gone. */
  remove: () => Promise<DeleteResult>;
  resumePolling: () => void;
}

/** One sandbox page; changing the id starts over and drops late answers. */
export function useSandboxDetail(id: string): SandboxDetailView {
  const [{ store, commands }] = useState(createSandboxDetail);
  const { route } = useLocation();
  const { status } = useDaytonaStatus();
  const sandbox = useStore(store, (state) => state.sandbox);
  const loading = useStore(store, (state) => state.loading);
  const error = useStore(store, (state) => state.error);
  const notFound = useStore(store, (state) => state.notFound);
  const pending = useStore(store, (state) => state.pending);
  const actionError = useStore(store, (state) => state.actionError);
  const pollStopped = useStore(store, (state) => state.pollStopped);

  useEffect(() => {
    void commands.open(id);
  }, [commands, id]);

  useEffect(() => commands.dispose, [commands]);

  usePoller(
    Boolean(sandbox) &&
      sandboxStateService.isTransitional(sandbox?.state ?? "") &&
      !pollStopped &&
      !pending,
    SANDBOX_POLL_INTERVAL_MS,
    commands.pollRound,
  );

  return {
    sandbox,
    actions: sandbox
      ? sandboxActionService.available(sandbox, status?.enabled !== false)
      : [],
    loading,
    error,
    notFound,
    pending,
    actionError,
    pollStopped,
    retry: commands.load,
    run: commands.run,
    remove: async () => {
      const result = await commands.remove();
      if (result.kind === "deleted" && commands.isCurrent(id))
        route(daytonaPathService.sandboxes, true);
      return result;
    },
    resumePolling: commands.resumePolling,
  };
}
