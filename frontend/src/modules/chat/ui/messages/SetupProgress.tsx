import { useId, useState } from "preact/hooks";
import { useSetupProgress } from "@/modules/chat/hooks/useSetupProgress.ts";
import type { SetupBlock } from "@/modules/chat/models/chatMessage.ts";
import { Check, ChevronDown, Loader, X } from "@/core/ui/icons.tsx";

/**
 * How far the sandbox of a chat in Daytona got before the agent could start.
 * Once it is ready the block is one quiet line that opens to the steps.
 */
export function SetupProgress({
  block,
  working,
}: {
  block: SetupBlock;
  /** The run is going and this is its newest block. */
  working: boolean;
}) {
  const view = useSetupProgress(block, working);
  const id = useId();
  const [open, setOpen] = useState(false);
  const steps = (
    <ul id={id} class="space-y-1.5">
      {view.steps.map((step) => (
        <li key={step.step} class="flex items-start gap-2 text-[13px]">
          <span class="mt-0.5 flex h-4 w-4 flex-none items-center justify-center">
            {step.state === "done" && (
              <Check class="h-3.5 w-3.5 text-accent-green" />
            )}
            {step.state === "current" && (
              <Loader class="h-3.5 w-3.5 motion-safe:animate-spin text-ink-300" />
            )}
            {step.state === "stopped" && <X class="h-3.5 w-3.5 text-ink-400" />}
          </span>
          <span class="min-w-0 flex-1">
            {step.state === "current" ? (
              <span role="status" class="text-ink-100">
                {step.label}
              </span>
            ) : (
              <span class="text-ink-200">
                {step.label}
                {step.state === "stopped" && (
                  <span class="text-ink-400"> (stopped)</span>
                )}
              </span>
            )}
            {step.detail && (
              <span class="block break-words text-xs text-ink-400">
                {step.detail}
              </span>
            )}
          </span>
        </li>
      ))}
    </ul>
  );
  if (!view.ready)
    return (
      <div class="rounded-card border border-line bg-tint px-3 py-2.5">
        {steps}
      </div>
    );
  return (
    <div class="text-[13px] text-ink-300">
      <button
        type="button"
        aria-expanded={open}
        aria-controls={id}
        onClick={() => setOpen(!open)}
        class="inline-flex min-h-8 items-center gap-1.5 rounded-control px-1 text-ink-300 hover:text-ink-100 max-md:min-h-11"
      >
        <Check class="h-3.5 w-3.5 text-accent-green" />
        {view.summary}
        <ChevronDown
          class={`h-3 w-3 transition-transform ${open ? "rotate-180" : ""}`}
        />
      </button>
      {open && <div class="mt-1 ps-1">{steps}</div>}
    </div>
  );
}
