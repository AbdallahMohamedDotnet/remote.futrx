import { useCallback } from "preact/hooks";
import type { RefObject } from "preact";

/**
 * After a change removed the control that had focus, the page falls back to the
 * body. This moves focus to a stable element, but only when it was lost, so a
 * user who moved on keeps their place.
 */
export function useFocusFallback(target: RefObject<HTMLElement>) {
  return useCallback(() => {
    setTimeout(() => {
      const active = document.activeElement;
      if (!active || active === document.body) target.current?.focus();
    }, 0);
  }, [target]);
}
