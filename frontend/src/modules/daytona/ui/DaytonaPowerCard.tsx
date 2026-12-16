import type { ConnectionSettings } from "@/modules/daytona/hooks/useConnectionSettings.ts";
import { DaytonaNotice } from "@/modules/daytona/ui/DaytonaNotice.tsx";
import { Loader } from "@/core/ui/icons.tsx";

/** The on/off switch, prominent while Daytona is connected but still off. */
export function DaytonaPowerCard({
  settings,
}: {
  settings: ConnectionSettings;
}) {
  const { limits } = settings;
  if (!limits) return null;
  const saving = settings.saving === "enable";
  const label = "Daytona";
  return (
    <section
      class={`rounded-card border p-4 ${
        limits.enabled
          ? "border-line bg-surface"
          : "border-accent-blue/40 bg-accent-blue/[0.06]"
      }`}
    >
      <div class="flex items-start gap-3">
        <div class="min-w-0 flex-1">
          <h2 class="text-[14.5px] font-semibold text-ink-50">
            {limits.enabled
              ? "Daytona is on"
              : "Daytona is connected but still off"}
          </h2>
          <p class="mt-0.5 text-[12.5px] leading-snug text-ink-300">
            {limits.enabled
              ? "People with permission can create, start and resume sandboxes. Turning it off keeps stopping, pausing and deleting available."
              : "Set the limits below first, then turn it on. Until then nobody can create, start or resume sandboxes."}
          </p>
        </div>
        {saving && <Loader class="mt-1 h-4 w-4 animate-spin text-ink-300" />}
        <button
          type="button"
          role="switch"
          aria-label={label}
          aria-checked={limits.enabled}
          disabled={settings.saving !== null}
          onClick={() => void settings.setEnabled(!limits.enabled)}
          class={`relative h-6 w-11 flex-none rounded-full transition-colors disabled:opacity-40 ${
            limits.enabled ? "bg-accent-blue" : "bg-ink-500"
          }`}
        >
          <span
            class={`absolute left-0.5 top-0.5 h-5 w-5 rounded-full transition-transform ${
              limits.enabled ? "translate-x-5 bg-on-accent" : "bg-white"
            }`}
          />
        </button>
      </div>
      {settings.notice?.section === "enable" && (
        <div class="mt-3">
          <DaytonaNotice tone="info">{settings.notice.text}</DaytonaNotice>
        </div>
      )}
      {settings.errors.enable && (
        <div class="mt-3">
          <DaytonaNotice tone="error">{settings.errors.enable}</DaytonaNotice>
        </div>
      )}
    </section>
  );
}
