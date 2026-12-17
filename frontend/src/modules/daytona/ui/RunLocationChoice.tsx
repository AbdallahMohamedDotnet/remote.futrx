import { useId } from "preact/hooks";
import type {
  DaytonaChatChoice,
  RunLocation,
} from "@/modules/daytona/hooks/useDaytonaChatChoice.ts";
import { TOUCH_TARGET } from "@/modules/daytona/constants/daytona.ts";

const CHOICES: { value: RunLocation; label: string }[] = [
  { value: "remote", label: "Remote" },
  { value: "daytona", label: "Daytona" },
];

/** Where this new chat runs. Remote is always the starting choice. */
export function RunLocationChoice({ choice }: { choice: DaytonaChatChoice }) {
  const id = useId();
  return (
    <div class="pointer-events-auto mx-auto flex w-full max-w-[43rem] items-center gap-3 px-5 pb-2">
      <span id={`${id}-label`} class="text-xs text-ink-400">
        Run in
      </span>
      <div
        role="radiogroup"
        aria-labelledby={`${id}-label`}
        class="inline-flex rounded-control border border-line bg-canvas p-0.5"
      >
        {CHOICES.map(({ value, label }) => (
          <label key={value} class="relative">
            <input
              type="radio"
              name={id}
              value={value}
              checked={choice.location === value}
              disabled={choice.starting}
              onChange={() => choice.setLocation(value)}
              class="peer sr-only"
            />
            <span
              class={`flex min-h-8 cursor-pointer items-center rounded-[7px] px-3 text-[12.5px] text-ink-300 transition-colors hover:text-ink-100 peer-checked:bg-tint-strong peer-checked:font-medium peer-checked:text-ink-50 peer-disabled:cursor-default peer-disabled:opacity-50 peer-focus-visible:outline peer-focus-visible:outline-2 peer-focus-visible:outline-accent-blue ${TOUCH_TARGET}`}
            >
              {label}
            </span>
          </label>
        ))}
      </div>
    </div>
  );
}
