import { useId, useState } from "preact/hooks";
import type { ConnectionSettings } from "@/modules/daytona/hooks/useConnectionSettings.ts";
import { useSandboxPresentation } from "@/modules/daytona/hooks/useSandboxPresentation.ts";
import {
  INPUT_CLASS,
  TOUCH_TARGET,
} from "@/modules/daytona/constants/daytona.ts";
import { DaytonaNotice } from "@/modules/daytona/ui/DaytonaNotice.tsx";
import { Loader } from "@/core/ui/icons.tsx";
import { Section } from "@/core/ui/Section.tsx";

/** The API address and key, plus the test and disconnect actions. */
export function ConnectionCard({ settings }: { settings: ConnectionSettings }) {
  const { format } = useSandboxPresentation();
  const urlId = useId();
  const keyId = useId();
  const [keyTouched, setKeyTouched] = useState(false);
  const { connection, plan, connectionDraft: draft } = settings;
  if (!connection || !plan) return null;
  const busy = settings.saving !== null;
  const showKeyError =
    plan.errors.apiKey && (plan.keyRequiredForUrl || keyTouched);
  const urlError = plan.errors.apiUrl;
  const keyMessage = showKeyError ? plan.errors.apiKey : settings.keyHint;
  const notice =
    settings.notice?.section === "connection" ||
    settings.notice?.section === "disconnect"
      ? settings.notice
      : null;
  const test = settings.test;

  return (
    <Section
      title="Connection"
      description="The Daytona account Remote creates sandboxes in."
      padded
    >
      <form
        class="space-y-3"
        noValidate
        onSubmit={(event) => {
          event.preventDefault();
          void settings.saveConnection();
        }}
      >
        <div class="flex flex-col gap-1.5">
          <label for={urlId} class="text-xs text-ink-300">
            API address
          </label>
          <input
            id={urlId}
            type="url"
            value={draft.apiUrl}
            onInput={(event) =>
              settings.setConnectionDraft({
                ...draft,
                apiUrl: event.currentTarget.value,
              })
            }
            aria-invalid={urlError ? true : undefined}
            aria-describedby={urlError ? `${urlId}-message` : undefined}
            disabled={busy}
            autocomplete="off"
            spellcheck={false}
            class={INPUT_CLASS}
          />
          {urlError && (
            <div id={`${urlId}-message`} class="text-xs text-accent-red">
              {urlError}
            </div>
          )}
        </div>

        <div class="flex flex-col gap-1.5">
          <label for={keyId} class="text-xs text-ink-300">
            API key
          </label>
          <input
            id={keyId}
            type="password"
            value={draft.apiKey}
            onInput={(event) => {
              setKeyTouched(true);
              settings.setConnectionDraft({
                ...draft,
                apiKey: event.currentTarget.value,
              });
            }}
            aria-invalid={showKeyError ? true : undefined}
            aria-describedby={keyMessage ? `${keyId}-message` : undefined}
            disabled={busy}
            autocomplete="off"
            data-1p-ignore
            spellcheck={false}
            class={INPUT_CLASS}
          />
          {keyMessage && (
            <div
              id={`${keyId}-message`}
              class={`text-xs ${showKeyError ? "text-accent-red" : "text-ink-400"}`}
            >
              {keyMessage}
            </div>
          )}
        </div>

        {settings.errors.connection && (
          <DaytonaNotice tone="error">
            {settings.errors.connection}
          </DaytonaNotice>
        )}

        <div class="flex flex-wrap items-center gap-2">
          <button
            type="submit"
            class={`btn btn-primary ${TOUCH_TARGET}`}
            disabled={busy || !plan.input}
          >
            {settings.saving === "connection" && (
              <Loader class="h-3.5 w-3.5 animate-spin" />
            )}
            {settings.saving === "connection"
              ? "Checking and saving…"
              : connection.keySet
                ? "Save changes"
                : "Connect"}
          </button>
          {connection.keySet && (
            <>
              <button
                type="button"
                class={`btn btn-secondary ${TOUCH_TARGET}`}
                disabled={busy || settings.connectionDirty}
                onClick={() => void settings.testConnection()}
              >
                {settings.saving === "test" && (
                  <Loader class="h-3.5 w-3.5 animate-spin" />
                )}
                Test connection
              </button>
              <button
                type="button"
                class={`btn btn-danger ${TOUCH_TARGET}`}
                disabled={busy}
                onClick={() => void settings.disconnect()}
              >
                Disconnect
              </button>
            </>
          )}
        </div>
        {connection.keySet && settings.connectionDirty && (
          <p class="text-xs text-ink-400">
            Test connection checks the saved connection. Save or discard your
            changes first.
          </p>
        )}
      </form>

      {settings.errors.test && (
        <DaytonaNotice tone="error">{settings.errors.test}</DaytonaNotice>
      )}
      {settings.errors.disconnect && (
        <DaytonaNotice tone="error">{settings.errors.disconnect}</DaytonaNotice>
      )}
      {notice &&
        (notice.section === "disconnect" &&
        settings.remainingSecrets.length > 0 ? (
          <DaytonaNotice tone="warning">
            <p>
              Disconnected. These secrets could not be deleted in Daytona.
              Delete them there:
            </p>
            <ul class="mt-1 list-disc ps-5">
              {settings.remainingSecrets.map((name) => (
                <li key={name} class="break-all font-mono">
                  {name}
                </li>
              ))}
            </ul>
          </DaytonaNotice>
        ) : (
          <DaytonaNotice tone="info">{notice.text}</DaytonaNotice>
        ))}
      {test &&
        (test.ok ? (
          <DaytonaNotice tone="info">
            Connected to the Daytona project
            {test.projectName ? ` ${test.projectName}` : ""}.
          </DaytonaNotice>
        ) : (
          <DaytonaNotice tone="error">
            <p>{test.reason || "The connection test failed."}</p>
            {test.missingPermissions.length > 0 && (
              <>
                <p class="mt-1">The API key is missing these permissions:</p>
                <ul class="list-disc ps-5">
                  {test.missingPermissions.map((permission) => (
                    <li key={permission} class="font-mono">
                      {permission}
                    </li>
                  ))}
                </ul>
              </>
            )}
          </DaytonaNotice>
        ))}

      {(connection.projectId ||
        connection.instanceId ||
        connection.checkedAt) && (
        <dl class="grid gap-2 text-[12.5px] sm:grid-cols-2">
          {connection.projectId && (
            <div class="min-w-0">
              <dt class="text-[11px] text-ink-400">Project id</dt>
              <dd class="break-all font-mono text-ink-200">
                {connection.projectId}
              </dd>
            </div>
          )}
          {connection.instanceId && (
            <div class="min-w-0">
              <dt class="text-[11px] text-ink-400">Instance id</dt>
              <dd class="break-all font-mono text-ink-200">
                {connection.instanceId}
              </dd>
            </div>
          )}
          {connection.checkedAt && (
            <div class="min-w-0">
              <dt class="text-[11px] text-ink-400">Last checked</dt>
              <dd class="text-ink-200">
                {format.dateTime(connection.checkedAt)}
              </dd>
            </div>
          )}
        </dl>
      )}
    </Section>
  );
}
