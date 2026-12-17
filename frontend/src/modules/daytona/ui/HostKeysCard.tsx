import { useRef } from "preact/hooks";
import type { ConnectionSettings } from "@/modules/daytona/hooks/useConnectionSettings.ts";
import { useFocusFallback } from "@/modules/daytona/hooks/useFocusFallback.ts";
import { DaytonaNotice } from "@/modules/daytona/ui/DaytonaNotice.tsx";
import { HostKeyItem } from "@/modules/daytona/ui/HostKeyItem.tsx";
import { Section } from "@/core/ui/Section.tsx";

/** The SSH host keys of the gateways, each confirmed by an administrator. */
export function HostKeysCard({ settings }: { settings: ConnectionSettings }) {
  const { hostKeyEntries: entries } = settings;
  const list = useRef<HTMLUListElement>(null);
  const keepFocus = useFocusFallback(list);
  const notice =
    settings.notice?.section === "hostKey" ? settings.notice : null;
  return (
    <Section
      title="SSH host keys"
      description="Remote connects to sandboxes over SSH through these gateways, and runs chats only with a key an administrator confirmed. Compare each fingerprint with the one Daytona publishes or gives you."
      padded
    >
      {entries.length === 0 ? (
        <p class="text-[13px] text-ink-300">
          None yet. Remote reads the host key when the connection is checked.
        </p>
      ) : (
        <ul ref={list} tabIndex={-1} class="space-y-2 focus:outline-none">
          {entries.map((entry) => (
            <HostKeyItem
              key={entry.id}
              entry={entry}
              disabled={settings.saving !== null}
              busy={settings.busyRow === entry.id}
              error={settings.rowErrors[entry.id]}
              onConfirm={() =>
                void settings.confirmHostKey(entry).then(keepFocus)
              }
            />
          ))}
        </ul>
      )}
      {notice && <DaytonaNotice tone="info">{notice.text}</DaytonaNotice>}
    </Section>
  );
}
