import { useId } from "preact/hooks";
import type { ConnectionSettings } from "@/modules/daytona/hooks/useConnectionSettings.ts";
import { useSandboxPresentation } from "@/modules/daytona/hooks/useSandboxPresentation.ts";
import {
  EMPTY_IMAGE_LIST_NOTICE,
  INPUT_CLASS,
  RESTRICTED_IMAGE_LIST_NOTICE,
  TOUCH_TARGET,
} from "@/modules/daytona/constants/daytona.ts";
import type { LimitsField } from "@/modules/daytona/models/daytonaViews.ts";
import { DaytonaNotice } from "@/modules/daytona/ui/DaytonaNotice.tsx";
import { Loader } from "@/core/ui/icons.tsx";
import { Section } from "@/core/ui/Section.tsx";

const NUMBER_FIELDS: {
  field: LimitsField & string;
  label: string;
  step?: number;
}[] = [
  { field: "maxSandboxesPerUser", label: "Sandboxes per user" },
  { field: "maxSandboxes", label: "Sandboxes in total" },
  { field: "maxCpu", label: "Max CPU per sandbox", step: 0.5 },
  { field: "maxMemoryGiB", label: "Max memory per sandbox (GiB)" },
  { field: "maxDiskGiB", label: "Max disk per sandbox (GiB)" },
  { field: "idleMinutes", label: "Idle minutes before pausing" },
];

/** Limits, allowed images and the network policy, saved together. */
export function LimitsForm({ settings }: { settings: ConnectionSettings }) {
  const { limits: limitsService } = useSandboxPresentation();
  const id = useId();
  const draft = settings.limitsDraft;
  if (!settings.limits || !draft || !settings.validation) return null;
  const errors = settings.validation.errors;
  const busy = settings.saving !== null;
  const imagesEmpty = limitsService.lines(draft.allowedImages).length === 0;
  const set = (patch: Partial<typeof draft>) =>
    settings.setLimitsDraft({ ...draft, ...patch });
  const textarea = (
    field: "allowedImages" | "allowDomains" | "allowCidrs",
    label: string,
    disabled = false,
  ) => (
    <div class="flex flex-col gap-1.5">
      <label for={`${id}-${field}`} class="text-xs text-ink-300">
        {label}
      </label>
      <textarea
        id={`${id}-${field}`}
        rows={4}
        value={draft[field]}
        disabled={disabled || busy}
        onInput={(event) => set({ [field]: event.currentTarget.value })}
        aria-invalid={errors[field] ? true : undefined}
        aria-describedby={errors[field] ? `${id}-${field}-message` : undefined}
        autocomplete="off"
        spellcheck={false}
        class={`${INPUT_CLASS} py-2 font-mono`}
      />
      {errors[field] && (
        <div id={`${id}-${field}-message`} class="text-xs text-accent-red">
          {errors[field]}
        </div>
      )}
    </div>
  );

  return (
    <Section
      title="Limits"
      description="What each person can create, and where sandboxes may connect."
      padded
    >
      <form
        class="space-y-4"
        noValidate
        onSubmit={(event) => {
          event.preventDefault();
          void settings.saveLimits();
        }}
      >
        <div class="grid gap-3 sm:grid-cols-2">
          {NUMBER_FIELDS.map(({ field, label, step }) => (
            <div key={field} class="flex flex-col gap-1.5">
              <label for={`${id}-${field}`} class="text-xs text-ink-300">
                {label}
              </label>
              <input
                id={`${id}-${field}`}
                type="number"
                inputMode={step ? "decimal" : "numeric"}
                min={step ?? 1}
                step={step ?? 1}
                value={draft[field] as string}
                disabled={busy}
                onInput={(event) => set({ [field]: event.currentTarget.value })}
                aria-invalid={errors[field] ? true : undefined}
                aria-describedby={
                  errors[field] ? `${id}-${field}-message` : undefined
                }
                class={INPUT_CLASS}
              />
              {errors[field] && (
                <div
                  id={`${id}-${field}-message`}
                  class="text-xs text-accent-red"
                >
                  {errors[field]}
                </div>
              )}
            </div>
          ))}
        </div>

        <div class="space-y-2">
          {textarea("allowedImages", "Allowed images, one per line")}
          <p
            class={`text-xs ${imagesEmpty ? "font-medium text-accent-orange" : "text-ink-400"}`}
          >
            {imagesEmpty
              ? EMPTY_IMAGE_LIST_NOTICE
              : RESTRICTED_IMAGE_LIST_NOTICE}
          </p>
          {settings.suggestions.length > 0 && (
            <div
              class="flex flex-wrap gap-1.5"
              aria-label="Add an image from the Daytona project"
              role="group"
            >
              {settings.suggestions.map((name) => (
                <button
                  key={name}
                  type="button"
                  class={`btn btn-secondary max-w-full ${TOUCH_TARGET}`}
                  disabled={busy}
                  onClick={() =>
                    settings.setLimitsDraft(
                      limitsService.withImage(draft, name),
                    )
                  }
                >
                  <span class="truncate">Add {name}</span>
                </button>
              ))}
            </div>
          )}
        </div>

        <div class="space-y-3 rounded-md border border-line p-3">
          <label class="flex items-start gap-3 text-[13px] text-ink-100">
            <button
              type="button"
              role="switch"
              aria-label="Block outbound network access"
              aria-checked={draft.blockAll}
              disabled={busy}
              onClick={() => set({ blockAll: !draft.blockAll })}
              class={`relative mt-0.5 h-6 w-11 flex-none rounded-full transition-colors disabled:opacity-40 ${
                draft.blockAll ? "bg-accent-blue" : "bg-ink-500"
              }`}
            >
              <span
                class={`absolute left-0.5 top-0.5 h-5 w-5 rounded-full transition-transform ${
                  draft.blockAll ? "translate-x-5 bg-on-accent" : "bg-white"
                }`}
              />
            </button>
            <span>
              Block outbound network access
              <span class="block text-xs text-ink-400">
                Sandboxes can then reach only the domains and ranges below.
              </span>
            </span>
          </label>
          {textarea(
            "allowDomains",
            "Allowed domains, one per line",
            !draft.blockAll,
          )}
          {textarea(
            "allowCidrs",
            "Allowed CIDR ranges, one per line",
            !draft.blockAll,
          )}
          {settings.clearsLists && (
            <p class="text-xs text-accent-orange">
              Saving with the block off clears the allowed domains and ranges.
            </p>
          )}
        </div>

        <div class="space-y-2 rounded-md border border-line p-3">
          <label class="flex items-start gap-3 text-[13px] text-ink-100">
            <button
              type="button"
              role="switch"
              aria-label="Send project secrets to Daytona"
              aria-checked={draft.sendProjectSecrets}
              disabled={busy}
              onClick={() =>
                set({ sendProjectSecrets: !draft.sendProjectSecrets })
              }
              class={`relative mt-0.5 h-6 w-11 flex-none rounded-full transition-colors disabled:opacity-40 ${
                draft.sendProjectSecrets ? "bg-accent-blue" : "bg-ink-500"
              }`}
            >
              <span
                class={`absolute left-0.5 top-0.5 h-5 w-5 rounded-full transition-transform ${
                  draft.sendProjectSecrets
                    ? "translate-x-5 bg-on-accent"
                    : "bg-white"
                }`}
              />
            </button>
            <span>
              Send project secrets to Daytona
              {!draft.sendProjectSecrets && (
                <span class="block text-xs text-ink-400">
                  Chats in Daytona get none of the project's secrets.
                </span>
              )}
            </span>
          </label>
          {draft.sendProjectSecrets && (
            <DaytonaNotice tone="warning">
              Every chat in Daytona will receive its project's secrets. Anything
              running in the sandbox can read them, and they leave this server.
            </DaytonaNotice>
          )}
        </div>

        {settings.errors.limits && (
          <DaytonaNotice tone="error">{settings.errors.limits}</DaytonaNotice>
        )}
        <button
          type="submit"
          class={`btn btn-primary ${TOUCH_TARGET}`}
          disabled={
            busy || !settings.limitsDirty || Object.keys(errors).length > 0
          }
        >
          {settings.saving === "limits" && (
            <Loader class="h-3.5 w-3.5 animate-spin" />
          )}
          Save limits
        </button>
        {settings.notice?.section === "limits" && (
          <DaytonaNotice tone="info">{settings.notice.text}</DaytonaNotice>
        )}
      </form>
    </Section>
  );
}
