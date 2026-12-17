import { useEffect, useId, useRef, useState } from "preact/hooks";
import { useDismissShortcut } from "@/core/hooks/useDismissShortcut.ts";
import { Cloud } from "@/core/ui/icons.tsx";

/** Says this chat's agent runs in a Daytona sandbox, and what that changes. */
export function DaytonaMarker({ sandboxPath }: { sandboxPath: string | null }) {
  const [open, setOpen] = useState(false);
  const id = useId();
  const root = useRef<HTMLDivElement>(null);
  const trigger = useRef<HTMLButtonElement>(null);

  function closeAndRestoreFocus() {
    setOpen(false);
    trigger.current?.focus();
  }

  useDismissShortcut(closeAndRestoreFocus, { enabled: open });
  useEffect(() => {
    if (!open) return;
    function closeOnOutsidePress(event: MouseEvent) {
      const target = event.target as Node | null;
      if (target && !root.current?.contains(target)) setOpen(false);
    }
    window.addEventListener("mousedown", closeOnOutsidePress);
    return () => window.removeEventListener("mousedown", closeOnOutsidePress);
  }, [open]);

  return (
    <div ref={root} class="flex-none">
      <button
        ref={trigger}
        type="button"
        aria-expanded={open}
        aria-controls={id}
        onClick={() => setOpen(!open)}
        class="inline-flex min-h-11 items-center gap-1.5 rounded-control px-2 text-[12.5px] text-ink-300 transition-colors hover:bg-tint-strong hover:text-ink-50"
      >
        <Cloud class="h-4 w-4 flex-none" />
        Daytona
      </button>
      {open && (
        <div
          id={id}
          role="group"
          aria-label="This chat runs in Daytona"
          class="absolute inset-x-0 top-full z-30 mx-auto mt-1 w-72 max-w-[calc(100%-2rem)] space-y-2 rounded-xl border border-line bg-raised p-3 text-[13px] text-ink-200 shadow-pop"
        >
          <p class="font-medium text-ink-50">
            This chat runs in a Daytona sandbox.
          </p>
          <p>
            {sandboxPath ? (
              <a
                href={sandboxPath}
                class="text-[var(--link)] underline-offset-2 hover:underline"
              >
                Open sandbox
              </a>
            ) : (
              "The sandbox is created with the first message."
            )}
          </p>
          <p class="text-ink-300">
            Not available in Daytona chats yet: files, terminal, Git, IDE,
            browser, previews, attachments, skills, forking, and switching agent
            or account.
          </p>
          <p class="text-ink-300">
            The sandbox stays when the chat is deleted.
          </p>
        </div>
      )}
    </div>
  );
}
