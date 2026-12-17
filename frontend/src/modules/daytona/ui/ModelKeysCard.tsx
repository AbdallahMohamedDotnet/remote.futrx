import { useEffect, useId, useRef, useState } from "preact/hooks";
import type { ConnectionSettings } from "@/modules/daytona/hooks/useConnectionSettings.ts";
import { useFocusFallback } from "@/modules/daytona/hooks/useFocusFallback.ts";
import { useSandboxPresentation } from "@/modules/daytona/hooks/useSandboxPresentation.ts";
import type { ModelKeyRow } from "@/modules/daytona/models/daytonaViews.ts";
import {
  INPUT_CLASS,
  TOUCH_TARGET,
} from "@/modules/daytona/constants/daytona.ts";
import { DaytonaNotice } from "@/modules/daytona/ui/DaytonaNotice.tsx";
import { Loader } from "@/core/ui/icons.tsx";
import { Section } from "@/core/ui/Section.tsx";

function ModelKeyItem({
  row,
  settings,
}: {
  row: ModelKeyRow;
  settings: ConnectionSettings;
}) {
  const { format } = useSandboxPresentation();
  const inputId = useId();
  const input = useRef<HTMLInputElement>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const [editing, setEditing] = useState(false);
  // The typed key lives only here: it is cleared on save and cancel, and goes
  // with the row when it unmounts.
  const [typed, setTyped] = useState("");
  const returnFocus = useRef(false);
  const keepFocus = useFocusFallback(trigger);
  const busy = settings.busyRow === row.provider;
  const disabled = settings.saving !== null;
  const error = settings.rowErrors[row.provider];

  useEffect(() => {
    if (editing) input.current?.focus();
    else if (returnFocus.current) trigger.current?.focus();
    returnFocus.current = false;
  }, [editing]);

  const close = () => {
    returnFocus.current = true;
    setTyped("");
    setEditing(false);
  };

  return (
    <li class="space-y-2 py-3 first:pt-0 last:pb-0">
      <div class="flex flex-wrap items-start gap-x-3 gap-y-2">
        <div class="min-w-0 flex-1">
          <div class="text-[13px] font-medium text-ink-50">
            {row.label}
            <span class="font-normal text-ink-400"> ({row.agent})</span>
          </div>
          <div class="text-[12.5px] text-ink-300">{row.summary}</div>
          {row.updatedAt ? (
            <div class="text-xs text-ink-400">
              Saved {format.dateTime(row.updatedAt)}
            </div>
          ) : null}
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <button
            ref={trigger}
            type="button"
            class={`btn btn-secondary ${TOUCH_TARGET}`}
            disabled={disabled || editing}
            onClick={() => setEditing(true)}
          >
            {row.keySet ? "Replace" : "Add key"}
          </button>
          {row.keySet && (
            <button
              type="button"
              class={`btn btn-danger ${TOUCH_TARGET}`}
              disabled={disabled || editing}
              onClick={() => void settings.removeModelKey(row).then(keepFocus)}
            >
              {busy && !editing && <Loader class="h-3.5 w-3.5 animate-spin" />}
              Remove
            </button>
          )}
        </div>
      </div>
      {editing && (
        <form
          class="space-y-2"
          noValidate
          onSubmit={(event) => {
            event.preventDefault();
            if (!typed.trim() || disabled) return;
            void settings.saveModelKey(row.provider, typed).then((saved) => {
              if (saved) close();
            });
          }}
        >
          <div class="flex flex-col gap-1.5">
            <label for={inputId} class="text-xs text-ink-300">
              {row.label} API key
            </label>
            <input
              ref={input}
              id={inputId}
              type="password"
              value={typed}
              onInput={(event) => setTyped(event.currentTarget.value)}
              readOnly={busy}
              autocomplete="off"
              data-1p-ignore
              spellcheck={false}
              class={INPUT_CLASS}
            />
          </div>
          <div class="flex flex-wrap items-center gap-2">
            <button
              type="submit"
              class={`btn btn-primary ${TOUCH_TARGET}`}
              disabled={disabled || !typed.trim()}
            >
              {busy && <Loader class="h-3.5 w-3.5 animate-spin" />}
              Save
            </button>
            <button
              type="button"
              class={`btn btn-secondary ${TOUCH_TARGET}`}
              disabled={busy}
              onClick={close}
            >
              Cancel
            </button>
          </div>
        </form>
      )}
      {error && <DaytonaNotice tone="error">{error}</DaytonaNotice>}
    </li>
  );
}

/** The shared keys chats in Daytona run on, one per agent provider. */
export function ModelKeysCard({ settings }: { settings: ConnectionSettings }) {
  const notice =
    settings.notice?.section === "modelKey" ? settings.notice : null;
  return (
    <Section
      title="Model keys"
      description={
        <>
          Chats in Daytona use these keys instead of anyone's own sign-in.
          Everyone who runs a chat in Daytona spends them. Each key is stored in
          Daytona as a secret that only works for the provider's own address.
          Remote keeps the last characters only.
        </>
      }
      padded
    >
      <ul class="divide-y divide-line">
        {settings.modelKeyRows.map((row) => (
          <ModelKeyItem key={row.provider} row={row} settings={settings} />
        ))}
      </ul>
      {notice && <DaytonaNotice tone="info">{notice.text}</DaytonaNotice>}
    </Section>
  );
}
