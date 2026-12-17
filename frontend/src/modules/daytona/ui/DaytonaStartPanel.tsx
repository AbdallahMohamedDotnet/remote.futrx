import { useId } from "preact/hooks";
import type { DaytonaChatChoice } from "@/modules/daytona/hooks/useDaytonaChatChoice.ts";
import { TOUCH_TARGET } from "@/modules/daytona/constants/daytona.ts";
import { DaytonaNotice } from "@/modules/daytona/ui/DaytonaNotice.tsx";
import { Loader } from "@/core/ui/icons.tsx";
import { ProviderIcon } from "@/core/ui/ProviderIcon.tsx";

/** Replaces the starters while Daytona is chosen for a new project chat. */
export function DaytonaStartPanel({
  choice,
  hasExtras,
}: {
  choice: DaytonaChatChoice;
  /** The composer holds attachments or selected skills. */
  hasExtras: boolean;
}) {
  const id = useId();
  const { options, repositoryNotice: notice } = choice;
  const { repository } = options;
  const busy = choice.starting;
  const checkAgain = (
    <button
      type="button"
      class={`btn btn-secondary ${TOUCH_TARGET}`}
      disabled={busy || choice.checking}
      onClick={choice.checkAgain}
    >
      {choice.checking && <Loader class="h-3.5 w-3.5 animate-spin" />}
      Check again
    </button>
  );
  return (
    <section
      aria-labelledby={`${id}-title`}
      class="turn-enter mx-auto w-full max-w-[43rem] space-y-3 px-5 pb-14 text-start"
    >
      <div>
        <h3 id={`${id}-title`} class="text-[15px] font-semibold text-ink-50">
          Start this chat in Daytona
        </h3>
        <p class="mt-0.5 text-[13px] text-ink-300">
          The agent works in a cloud sandbox instead of this server. This cannot
          be changed once the chat has started.
        </p>
      </div>

      {!options.available && (
        <DaytonaNotice tone="warning" action={checkAgain}>
          {options.reason || "Daytona is not available for this project."}
        </DaytonaNotice>
      )}

      {choice.providers.length > 0 && (
        <fieldset class="space-y-1.5" disabled={busy}>
          <legend class="text-xs text-ink-300">Agent</legend>
          {choice.providers.map((entry) => (
            <label
              key={entry.id}
              class={`relative flex cursor-pointer items-center gap-2.5 rounded-lg border border-line px-3 py-2 text-[13px] text-ink-100 has-[:checked]:border-accent-blue/60 has-[:checked]:bg-accent-blue/[0.06] has-[:focus-visible]:outline has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-accent-blue ${TOUCH_TARGET}`}
            >
              <input
                type="radio"
                name={`${id}-agent`}
                value={entry.id}
                checked={choice.provider === entry.id}
                onChange={() => choice.setProvider(entry.id)}
                class="sr-only"
              />
              <ProviderIcon provider={entry.id} />
              {entry.label}
            </label>
          ))}
        </fieldset>
      )}
      {choice.unavailable.length > 0 && (
        <details class="text-[13px] text-ink-300">
          <summary class={`cursor-pointer ${TOUCH_TARGET}`}>
            Agents that cannot run in Daytona ({choice.unavailable.length})
          </summary>
          <ul class="mt-1 space-y-1 ps-4">
            {choice.unavailable.map((entry) => (
              <li key={entry.id}>
                <span class="font-medium text-ink-200">{entry.label}</span>
                {": "}
                {entry.reason}
              </li>
            ))}
          </ul>
        </details>
      )}

      <dl class="grid grid-cols-[auto_1fr] gap-x-3 gap-y-2 text-[12.5px]">
        {repository.origin && (
          <>
            <dt class="text-ink-400">Repository</dt>
            <dd class="break-all font-mono text-ink-100">
              {repository.origin}
            </dd>
          </>
        )}
        {repository.branch && (
          <>
            <dt class="text-ink-400">Branch</dt>
            <dd class="break-all font-mono text-ink-100">
              {repository.branch}
            </dd>
          </>
        )}
        {repository.commit && (
          <>
            <dt class="text-ink-400">Commit</dt>
            <dd
              class="break-all font-mono text-ink-100"
              title={repository.commit}
            >
              {choice.shortCommit}
            </dd>
          </>
        )}
      </dl>
      {notice?.tone === "error" && (
        <DaytonaNotice tone="error" action={checkAgain}>
          {notice.text}
        </DaytonaNotice>
      )}
      {notice?.tone === "warning" && (
        <DaytonaNotice tone="warning" action={checkAgain}>
          {notice.text}
        </DaytonaNotice>
      )}

      <p class="text-[12.5px] text-ink-300">{choice.keySentence}</p>
      {options.sendsProjectSecrets ? (
        <DaytonaNotice tone="warning">{choice.secretsSentence}</DaytonaNotice>
      ) : (
        <p class="text-[12.5px] text-ink-300">{choice.secretsSentence}</p>
      )}
      {hasExtras && (
        <p class="text-[12.5px] text-ink-300">
          Attached files and selected skills are not carried over.
        </p>
      )}

      {choice.checkError && (
        <DaytonaNotice tone="error">{choice.checkError}</DaytonaNotice>
      )}
      {choice.startError && (
        <DaytonaNotice tone="error">{choice.startError}</DaytonaNotice>
      )}
      <button
        type="button"
        class={`btn btn-primary ${TOUCH_TARGET}`}
        disabled={busy || !!choice.startBlock}
        onClick={choice.start}
      >
        {busy && <Loader class="h-3.5 w-3.5 animate-spin" />}
        {busy ? "Starting…" : "Start in Daytona"}
      </button>
    </section>
  );
}
