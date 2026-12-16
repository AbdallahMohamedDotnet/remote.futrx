import { useCallback, useEffect, useMemo, useState } from "preact/hooks";
import { useStore } from "zustand";
import {
  ALL_STATES_FILTER,
  SANDBOX_POLL_INTERVAL_MS,
} from "@/modules/daytona/constants/daytona.ts";
import type {
  Sandbox,
  SandboxScope,
} from "@/modules/daytona/models/daytona.ts";
import type { SandboxFilters } from "@/modules/daytona/models/daytonaViews.ts";
import { createSandboxList } from "@/modules/daytona/state/memory/sandboxList.ts";
import { sandboxListService } from "@/modules/daytona/services/sandboxListService.ts";
import { usePoller } from "@/modules/daytona/hooks/usePoller.ts";
import { useSandboxRelations } from "@/modules/daytona/hooks/useSandboxRelations.ts";

const NO_FILTERS: SandboxFilters = { search: "", state: ALL_STATES_FILTER };

export interface SandboxList {
  scope: SandboxScope;
  sandboxes: Sandbox[];
  visible: Sandbox[];
  filters: SandboxFilters;
  filtering: boolean;
  hasMore: boolean;
  loaded: boolean;
  loading: boolean;
  loadingMore: boolean;
  error: string | null;
  pollStopped: boolean;
  setFilters: (filters: SandboxFilters) => void;
  clearFilters: () => void;
  setScope: (scope: SandboxScope) => void;
  refresh: () => Promise<void>;
  loadMore: () => Promise<void>;
  add: (sandbox: Sandbox) => void;
  resumePolling: () => void;
}

/** The sandbox list for one mounted screen, with paging, filters and live updates. */
export function useSandboxList(): SandboxList {
  const [{ store, commands }] = useState(createSandboxList);
  const relations = useSandboxRelations();
  const [filters, setFilters] = useState(NO_FILTERS);
  const scope = useStore(store, (state) => state.scope);
  const sandboxes = useStore(store, (state) => state.sandboxes);
  const cursor = useStore(store, (state) => state.cursor);
  const loaded = useStore(store, (state) => state.loaded);
  const loading = useStore(store, (state) => state.loading);
  const loadingMore = useStore(store, (state) => state.loadingMore);
  const error = useStore(store, (state) => state.error);
  const pollStopped = useStore(store, (state) => state.pollStopped);

  useEffect(() => {
    void commands.refresh();
    return commands.dispose;
  }, [commands]);

  const changing = sandboxListService.transitionalIds(sandboxes).length > 0;
  usePoller(
    changing && !pollStopped,
    SANDBOX_POLL_INTERVAL_MS,
    commands.pollRound,
  );

  const visible = useMemo(
    () => sandboxListService.visible(sandboxes, filters, relations.projectName),
    [sandboxes, filters, relations.projectName],
  );
  const setScope = useCallback(
    (next: SandboxScope) => {
      setFilters(NO_FILTERS);
      void commands.setScope(next);
    },
    [commands],
  );

  return {
    scope,
    sandboxes,
    visible,
    filters,
    filtering: sandboxListService.isFiltering(filters),
    hasMore: cursor !== "",
    loaded,
    loading,
    loadingMore,
    error,
    pollStopped,
    setFilters,
    clearFilters: () => setFilters(NO_FILTERS),
    setScope,
    refresh: commands.refresh,
    loadMore: commands.loadMore,
    add: commands.add,
    resumePolling: commands.resumePolling,
  };
}
