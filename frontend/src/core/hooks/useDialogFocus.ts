import { useEffect, useLayoutEffect, useRef } from "preact/hooks";
import { focusTrapService } from "@/core/services/focusTrapService.ts";

const FOCUSABLE =
  'a[href], button:not([disabled]), input:not([disabled]):not([type="hidden"]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])';

/**
 * Keeps keyboard focus in a dialog while it is open and gives it back to
 * whatever opened it. A control inside that takes focus itself still wins.
 */
export function useDialogFocus(open: boolean) {
  const dialog = useRef<HTMLDivElement>(null);

  useLayoutEffect(() => {
    if (!open) return;
    const opener = document.activeElement as HTMLElement | null;
    if (!dialog.current?.contains(document.activeElement))
      dialog.current?.focus();
    return () => {
      const current = document.activeElement;
      const lost =
        !current ||
        current === document.body ||
        Boolean(dialog.current?.contains(current));
      if (lost && opener?.isConnected) opener.focus();
    };
  }, [open]);

  // A control that is disabled or removed while focused (a form that locks
  // during a request) drops focus to nothing, and Tab would then leave the
  // dialog. Focus elsewhere, such as a stacked dialog, is left alone.
  useEffect(() => {
    const root = dialog.current;
    if (!open || !root) return;
    const restore = () => {
      const current = document.activeElement;
      const lost =
        !current ||
        current === document.body ||
        (root.contains(current) && current.matches(":disabled"));
      if (lost) root.focus();
    };
    const observer = new MutationObserver(restore);
    observer.observe(root, {
      subtree: true,
      childList: true,
      attributes: true,
      attributeFilter: ["disabled"],
    });
    return () => observer.disconnect();
  }, [open]);

  const onKeyDown = (event: KeyboardEvent) => {
    if (event.key !== "Tab" || !dialog.current) return;
    const nodes = Array.from(
      dialog.current.querySelectorAll<HTMLElement>(FOCUSABLE),
    ).filter((node) => node.getClientRects().length > 0);
    if (nodes.length === 0) {
      event.preventDefault();
      dialog.current.focus();
      return;
    }
    const target = focusTrapService.wrap(
      nodes.indexOf(document.activeElement as HTMLElement),
      nodes.length,
      event.shiftKey,
    );
    if (target !== null) {
      event.preventDefault();
      nodes[target].focus();
    }
  };

  return { dialog, onKeyDown };
}
