import type { HostKeyEntry } from "@/modules/daytona/models/daytonaViews.ts";
import { TOUCH_TARGET } from "@/modules/daytona/constants/daytona.ts";
import { DaytonaNotice } from "@/modules/daytona/ui/DaytonaNotice.tsx";
import { AlertTriangle, Loader } from "@/core/ui/icons.tsx";

function Fingerprint({ label, value }: { label: string; value: string }) {
  return (
    <div class="min-w-0">
      <div class="text-[11px] text-ink-400">{label}</div>
      <div class="break-all font-mono text-[12.5px] text-ink-100">{value}</div>
    </div>
  );
}

/** One gateway host key and, until it is confirmed, the way to confirm it. */
export function HostKeyItem({
  entry,
  disabled,
  busy,
  error,
  onConfirm,
}: {
  entry: HostKeyEntry;
  disabled: boolean;
  busy: boolean;
  error?: string;
  onConfirm: () => void;
}) {
  const changed = entry.status === "changed";
  const pending = entry.status === "pending";
  const action = (label: string) => (
    <button
      type="button"
      class={`btn ${changed ? "btn-danger" : "btn-secondary"} ${TOUCH_TARGET}`}
      disabled={disabled}
      onClick={onConfirm}
    >
      {busy && <Loader class="h-3.5 w-3.5 animate-spin" />}
      {label}
    </button>
  );
  return (
    <li
      class={`space-y-2 rounded-lg border px-3 py-2.5 ${
        changed
          ? "border-2 border-accent-red bg-accent-red/[0.08]"
          : pending
            ? "border-accent-orange/40 bg-accent-orange/[0.06]"
            : "border-line"
      }`}
    >
      {changed && (
        <div role="alert" class="space-y-2">
          <div class="flex items-center gap-2 text-[13px] font-semibold text-accent-red">
            <AlertTriangle class="h-4 w-4 flex-none" />
            This host key has changed
          </div>
          <p class="text-[13px] text-ink-200">
            Chats in Daytona are blocked. This can be a planned change by
            Daytona, or someone intercepting the connection. Check the new
            fingerprint with Daytona before you confirm it.
          </p>
        </div>
      )}
      <div class="flex flex-wrap items-baseline gap-x-2 gap-y-1">
        <span class="break-all font-mono text-[13px] text-ink-50">
          {entry.address}
        </span>
        <span
          class={`text-xs font-medium ${
            changed
              ? "text-accent-red"
              : pending
                ? "text-accent-orange"
                : "text-ink-300"
          }`}
        >
          {entry.statusLabel}
        </span>
      </div>
      {pending && (
        <p class="text-[13px] text-ink-200">
          Chats cannot run in Daytona until you confirm it.
        </p>
      )}
      <Fingerprint
        label={changed ? "New fingerprint" : "Fingerprint"}
        value={entry.fingerprint}
      />
      {changed && entry.previousFingerprint && (
        <Fingerprint
          label="Previous fingerprint"
          value={entry.previousFingerprint}
        />
      )}
      {changed && action("Confirm the new key…")}
      {pending && action("Confirm this key…")}
      {error && <DaytonaNotice tone="error">{error}</DaytonaNotice>}
    </li>
  );
}
