import { useConnectionSettings } from "@/modules/daytona/hooks/useConnectionSettings.ts";
import { TOUCH_TARGET } from "@/modules/daytona/constants/daytona.ts";
import { ConnectionCard } from "@/modules/daytona/ui/ConnectionCard.tsx";
import { DaytonaFrame } from "@/modules/daytona/ui/DaytonaFrame.tsx";
import { DaytonaNotice } from "@/modules/daytona/ui/DaytonaNotice.tsx";
import { DaytonaPowerCard } from "@/modules/daytona/ui/DaytonaPowerCard.tsx";
import { HostKeysCard } from "@/modules/daytona/ui/HostKeysCard.tsx";
import { LimitsForm } from "@/modules/daytona/ui/LimitsForm.tsx";
import { ModelKeysCard } from "@/modules/daytona/ui/ModelKeysCard.tsx";
import { Skeleton } from "@/core/ui/Skeleton.tsx";

function ConnectionPanel() {
  const settings = useConnectionSettings();
  if (settings.error && !settings.connection)
    return (
      <DaytonaNotice
        tone="error"
        action={
          <button
            type="button"
            class={`btn btn-secondary ${TOUCH_TARGET}`}
            onClick={() => void settings.reload()}
          >
            Retry
          </button>
        }
      >
        {settings.error}
      </DaytonaNotice>
    );
  const { connection } = settings;
  if (!connection)
    return (
      <div role="status" aria-label="Loading connection" class="space-y-2">
        <Skeleton class="h-40 w-full" />
      </div>
    );
  return (
    <div class="space-y-3">
      {settings.error && (
        <DaytonaNotice
          tone="error"
          action={
            // Loading again would strand a save that is still running.
            <button
              type="button"
              class={`btn btn-secondary ${TOUCH_TARGET}`}
              disabled={settings.saving !== null}
              onClick={() => void settings.reload()}
            >
              Retry
            </button>
          }
        >
          {settings.error}
        </DaytonaNotice>
      )}
      <ConnectionCard settings={settings} />
      <DaytonaPowerCard settings={settings} />
      {connection.keySet && <ModelKeysCard settings={settings} />}
      {connection.keySet && <HostKeysCard settings={settings} />}
      <LimitsForm settings={settings} />
    </div>
  );
}

export function ConnectionScreen() {
  return (
    <DaytonaFrame section="connection">
      <ConnectionPanel />
    </DaytonaFrame>
  );
}
