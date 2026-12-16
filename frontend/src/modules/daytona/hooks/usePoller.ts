import { useEffect, useRef } from "preact/hooks";

/**
 * Calls `tick` repeatedly while enabled. The next call waits for the last to
 * finish, so rounds never overlap. It pauses while the page is hidden and runs
 * one round as soon as the page is visible again.
 */
export function usePoller(
  enabled: boolean,
  intervalMs: number,
  tick: () => Promise<void>,
): void {
  const latest = useRef(tick);
  latest.current = tick;

  useEffect(() => {
    if (!enabled) return;
    let timer: number | undefined;
    let running = false;
    let active = true;
    const round = async () => {
      window.clearTimeout(timer);
      if (running || document.hidden) return;
      running = true;
      try {
        await latest.current();
      } finally {
        running = false;
      }
      if (active && !document.hidden)
        timer = window.setTimeout(round, intervalMs);
    };
    const onVisibility = () => {
      if (!document.hidden) void round();
    };
    timer = window.setTimeout(round, intervalMs);
    document.addEventListener("visibilitychange", onVisibility);
    return () => {
      active = false;
      window.clearTimeout(timer);
      document.removeEventListener("visibilitychange", onVisibility);
    };
  }, [enabled, intervalMs]);
}
