import { SandboxWorkspace } from "@/modules/daytona/ui/SandboxWorkspace.tsx";
import { useDaytonaStatus } from "@/modules/daytona/hooks/useDaytonaStatus.ts";
import { useEffect, useRef, useState } from "preact/hooks";
import { useConfirm } from "@/core/hooks/useConfirm.ts";
import { useSandboxDetail } from "@/modules/daytona/hooks/useSandboxDetail.ts";
import { useSandboxPresentation } from "@/modules/daytona/hooks/useSandboxPresentation.ts";
import { useSandboxRelations } from "@/modules/daytona/hooks/useSandboxRelations.ts";
import { TOUCH_TARGET } from "@/modules/daytona/constants/daytona.ts";
import type { SandboxAction } from "@/modules/daytona/models/daytona.ts";
import { DaytonaFrame } from "@/modules/daytona/ui/DaytonaFrame.tsx";
import { DaytonaNotice } from "@/modules/daytona/ui/DaytonaNotice.tsx";
import { DeleteSandboxDialog } from "@/modules/daytona/ui/DeleteSandboxDialog.tsx";
import { SandboxFacts } from "@/modules/daytona/ui/SandboxFacts.tsx";
import { SandboxStateBadge } from "@/modules/daytona/ui/SandboxStateBadge.tsx";
import { ArrowLeft, Loader } from "@/core/ui/icons.tsx";
import { Skeleton } from "@/core/ui/Skeleton.tsx";

function SandboxDetailPanel({ sandboxId }: { sandboxId: string }) {
  const detail = useSandboxDetail(sandboxId);
  const { status } = useDaytonaStatus();
  const relations = useSandboxRelations();
  const { actions, paths } = useSandboxPresentation();
  const confirm = useConfirm();
  const [deleting, setDeleting] = useState(false);
  const heading = useRef<HTMLHeadingElement>(null);
  const wasPending = useRef(false);
  const { sandbox, pending } = detail;

  // The pressed button can disappear with the new state; keep focus on the page.
  useEffect(() => {
    if (wasPending.current && !pending) heading.current?.focus();
    wasPending.current = pending !== null;
  }, [pending]);

  const back = (
    <a
      href={paths.sandboxes}
      class={`inline-flex items-center gap-1.5 text-[13px] text-accent-blue hover:underline ${TOUCH_TARGET}`}
    >
      <ArrowLeft class="h-3.5 w-3.5" /> Back to sandboxes
    </a>
  );

  if (detail.notFound)
    return (
      <div class="space-y-3">
        <DaytonaNotice tone="warning">
          This sandbox does not exist or you cannot see it.
        </DaytonaNotice>
        {back}
      </div>
    );
  if (!sandbox) {
    return (
      <div class="space-y-3">
        {back}
        {detail.error ? (
          <DaytonaNotice
            tone="error"
            action={
              <button
                type="button"
                class={`btn btn-secondary ${TOUCH_TARGET}`}
                onClick={() => void detail.retry()}
              >
                Retry
              </button>
            }
          >
            {detail.error}
          </DaytonaNotice>
        ) : (
          <div role="status" aria-label="Loading sandbox" class="space-y-2">
            <Skeleton class="h-8 w-1/2" />
            <Skeleton class="h-40 w-full" />
          </div>
        )}
      </div>
    );
  }

  const run = async (action: SandboxAction) => {
    if (action === "delete") return setDeleting(true);
    if (
      action === "stop" &&
      !(await confirm({
        title: "Stop sandbox",
        message: "Running processes end. Files are kept.",
        confirmLabel: "Stop",
        tone: "neutral",
      }))
    )
      return;
    await detail.run(action);
  };

  return (
    <div class="space-y-3">
      {back}
      <div class="flex flex-wrap items-center gap-3">
        <h2
          ref={heading}
          tabIndex={-1}
          class="min-w-0 break-all text-[18px] font-semibold text-ink-50 outline-none"
        >
          {sandbox.name}
        </h2>
        <SandboxStateBadge state={sandbox.state} />
      </div>

      {!sandbox.managed && (
        <DaytonaNotice tone="info">
          This sandbox was not created by this Remote server, so it is read only
          here.
        </DaytonaNotice>
      )}
      {sandbox.lastError && (
        <DaytonaNotice tone="error">{sandbox.lastError}</DaytonaNotice>
      )}
      {detail.actionError && (
        <DaytonaNotice tone="error">{detail.actionError}</DaytonaNotice>
      )}
      {detail.pollStopped && (
        <DaytonaNotice
          tone="warning"
          action={
            <button
              type="button"
              class={`btn btn-secondary ${TOUCH_TARGET}`}
              onClick={detail.resumePolling}
            >
              Retry
            </button>
          }
        >
          Live updates stopped. The state shown may be out of date.
        </DaytonaNotice>
      )}

      {detail.actions.length > 0 && (
        <div
          class="flex flex-wrap gap-2"
          role="group"
          aria-label="Sandbox actions"
        >
          {detail.actions.map((action) => (
            <button
              key={action}
              type="button"
              class={`btn ${action === "delete" ? "btn-danger" : "btn-secondary"} ${TOUCH_TARGET}`}
              disabled={pending !== null}
              onClick={() => void run(action)}
            >
              {pending === action && (
                <Loader class="h-3.5 w-3.5 animate-spin" />
              )}
              {pending === action
                ? actions.pendingLabel(action)
                : actions.label(action)}
            </button>
          ))}
        </div>
      )}

      {sandbox.managed &&
        sandbox.state === "started" &&
        status?.enabled &&
        detail.actions.length > 0 && <SandboxWorkspace id={sandbox.id} />}

      <SandboxFacts sandbox={sandbox} relations={relations} />

      {deleting && (
        <DeleteSandboxDialog
          name={sandbox.name}
          onClose={() => setDeleting(false)}
          onDelete={detail.remove}
        />
      )}
    </div>
  );
}

export function SandboxDetail({ sandboxId }: { sandboxId: string }) {
  return (
    <DaytonaFrame section="sandboxes">
      <SandboxDetailPanel key={sandboxId} sandboxId={sandboxId} />
    </DaytonaFrame>
  );
}
