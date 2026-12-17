import { useEffect, useMemo } from "preact/hooks";
import { useStore } from "zustand";
import { createDaytonaChatOptions } from "@/modules/daytona/state/memory/daytonaChatOptions.ts";
import type { DaytonaChatOptions } from "@/modules/daytona/models/daytona.ts";

export interface DaytonaChatOptionsView {
  options: DaytonaChatOptions | null;
  loading: boolean;
  /** The last read failed; options from an earlier read are kept. */
  error: string | null;
  reload: () => Promise<void>;
}

/**
 * What a project's chats can start in Daytona. It reads only while `enabled`,
 * which the empty chat on screen decides, so no other screen asks.
 */
export function useDaytonaChatOptions(
  projectId: string | undefined,
  enabled: boolean,
): DaytonaChatOptionsView {
  const { store, commands } = useMemo(
    () => createDaytonaChatOptions(projectId ?? ""),
    [projectId],
  );
  const active = enabled && !!projectId;
  useEffect(() => {
    if (!active) return;
    void commands.load();
    return commands.dispose;
  }, [active, commands]);
  return {
    options: useStore(store, (state) => state.options),
    loading: useStore(store, (state) => state.loading),
    error: useStore(store, (state) => state.error),
    reload: commands.load,
  };
}
