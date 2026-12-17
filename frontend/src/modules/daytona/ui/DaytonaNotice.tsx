import type { ComponentChildren } from "preact";
import { AlertCircle, AlertTriangle, Info } from "@/core/ui/icons.tsx";

const TONES = {
  error: {
    box: "border-accent-red/30 bg-accent-red/[0.08] text-accent-red",
    Icon: AlertCircle,
  },
  warning: {
    box: "border-accent-orange/30 bg-accent-orange/[0.08] text-accent-orange",
    Icon: AlertTriangle,
  },
  info: { box: "border-line bg-tint text-ink-200", Icon: Info },
} as const;

/** A message with an icon: errors announce themselves, the rest are polite. */
export function DaytonaNotice({
  tone,
  children,
  action,
}: {
  tone: keyof typeof TONES;
  children: ComponentChildren;
  action?: ComponentChildren;
}) {
  const { box, Icon } = TONES[tone];
  return (
    <div
      role={tone === "error" ? "alert" : "status"}
      class={`flex flex-wrap items-start gap-2.5 rounded-lg border px-3 py-2.5 text-[13px] ${box}`}
    >
      <Icon class="mt-0.5 h-4 w-4 flex-none" />
      <div class="min-w-[min(100%,14rem)] flex-1 break-words">{children}</div>
      {action}
    </div>
  );
}
