import { STATE_TONE_CLASSES } from "@/modules/daytona/constants/daytona.ts";
import { useSandboxPresentation } from "@/modules/daytona/hooks/useSandboxPresentation.ts";

/** State as text with a dot: colour alone never carries the meaning. */
export function SandboxStateBadge({ state }: { state: string }) {
  const { states } = useSandboxPresentation();
  const tone = states.tone(state);
  return (
    <span class="inline-flex items-center gap-1.5 rounded-full border border-line bg-tint px-2 py-0.5 text-[12px] text-ink-100">
      <span
        aria-hidden="true"
        class={`h-2 w-2 flex-none rounded-full ${STATE_TONE_CLASSES[tone]} ${
          states.isTransitional(state) ? "animate-pulse" : ""
        }`}
      />
      <span class="truncate">{states.label(state)}</span>
    </span>
  );
}
