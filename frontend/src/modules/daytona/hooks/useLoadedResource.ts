import { useCallback, useEffect, useRef, useState } from "preact/hooks";
import { messageOf } from "@/core/errors/messageOf.ts";

export interface LoadedResource<T> {
  data: T | null;
  loading: boolean;
  error: string | null;
  reload: () => Promise<void>;
}

/** Loads one read-only resource; only the latest request may publish. */
export function useLoadedResource<T>(
  load: () => Promise<T>,
  enabled = true,
): LoadedResource<T> {
  const [state, setState] = useState<{
    data: T | null;
    loading: boolean;
    error: string | null;
  }>({ data: null, loading: enabled, error: null });
  const sequence = useRef(0);

  const reload = useCallback(async () => {
    const current = ++sequence.current;
    setState((previous) => ({ ...previous, loading: true, error: null }));
    try {
      const data = await load();
      if (current === sequence.current)
        setState({ data, loading: false, error: null });
    } catch (cause) {
      if (current === sequence.current)
        setState((previous) => ({
          ...previous,
          loading: false,
          error: messageOf(cause, "Could not load this."),
        }));
    }
  }, [load]);

  useEffect(() => {
    if (!enabled) return;
    void reload();
    return () => {
      sequence.current++;
    };
  }, [enabled, reload]);

  return { ...state, reload };
}
