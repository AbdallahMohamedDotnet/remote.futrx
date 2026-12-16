import { useUsage } from "@/modules/daytona/hooks/useDaytonaResources.ts";
import { TOUCH_TARGET } from "@/modules/daytona/constants/daytona.ts";
import { DaytonaFrame } from "@/modules/daytona/ui/DaytonaFrame.tsx";
import { DaytonaNotice } from "@/modules/daytona/ui/DaytonaNotice.tsx";
import { Loader } from "@/core/ui/icons.tsx";
import { Section } from "@/core/ui/Section.tsx";
import { Skeleton } from "@/core/ui/Skeleton.tsx";

function Meter({
  label,
  value,
  max,
  text,
}: {
  label: string;
  value: number;
  max: number;
  text: string;
}) {
  const percent = max > 0 ? Math.min(100, (value / max) * 100) : 0;
  return (
    <div class="space-y-1.5">
      <div class="flex items-baseline justify-between gap-3 text-[13px]">
        <span class="text-ink-300">{label}</span>
        <span class="text-ink-50">{text}</span>
      </div>
      {max > 0 && (
        <div
          role="meter"
          aria-label={label}
          aria-valuemin={0}
          aria-valuemax={max}
          aria-valuenow={value}
          aria-valuetext={text}
          class="h-2 overflow-hidden rounded-full bg-tint-strong"
        >
          <div
            class="h-full rounded-full bg-accent-blue"
            style={{ width: `${percent}%` }}
          />
        </div>
      )}
    </div>
  );
}

function UsagePanel() {
  const usage = useUsage();
  const view = usage.data;
  return (
    <Section
      title="Usage"
      description="Sandbox count and spending as Daytona reports them."
      action={
        <button
          type="button"
          class={`btn btn-secondary ${TOUCH_TARGET}`}
          disabled={usage.loading}
          onClick={() => void usage.reload()}
        >
          {usage.loading && <Loader class="h-3.5 w-3.5 animate-spin" />}
          Refresh
        </button>
      }
      padded
    >
      {usage.error && (
        <DaytonaNotice
          tone="error"
          action={
            !view ? (
              <button
                type="button"
                class={`btn btn-secondary ${TOUCH_TARGET}`}
                onClick={() => void usage.reload()}
              >
                Retry
              </button>
            ) : undefined
          }
        >
          {usage.error}
        </DaytonaNotice>
      )}
      {!view && usage.loading && (
        <div role="status" aria-label="Loading usage" class="space-y-2">
          <Skeleton class="h-10 w-full" />
          <Skeleton class="h-10 w-full" />
        </div>
      )}
      {view && (
        <div class="space-y-4">
          {view.warnings.map((warning) => (
            <DaytonaNotice key={warning} tone="warning">
              {warning}
            </DaytonaNotice>
          ))}
          <Meter label="Sandboxes" {...view.sandboxes} />
          {view.spend && <Meter label="Spent this period" {...view.spend} />}
          {view.facts.length > 0 && (
            <dl class="grid gap-2 text-[12.5px] sm:grid-cols-2">
              {view.facts.map((fact) => (
                <div key={fact.label}>
                  <dt class="text-[11px] text-ink-400">{fact.label}</dt>
                  <dd class="text-ink-100">{fact.value}</dd>
                </div>
              ))}
            </dl>
          )}
        </div>
      )}
    </Section>
  );
}

export function UsageScreen() {
  return (
    <DaytonaFrame section="usage">
      <UsagePanel />
    </DaytonaFrame>
  );
}
