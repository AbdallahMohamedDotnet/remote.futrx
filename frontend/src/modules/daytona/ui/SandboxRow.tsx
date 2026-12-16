import type { ComponentChildren } from "preact";
import type { Sandbox } from "@/modules/daytona/models/daytona.ts";
import type { SandboxRelations } from "@/modules/daytona/models/daytonaViews.ts";
import { TOUCH_TARGET } from "@/modules/daytona/constants/daytona.ts";
import { useSandboxPresentation } from "@/modules/daytona/hooks/useSandboxPresentation.ts";
import { SandboxLinkText } from "@/modules/daytona/ui/SandboxLinks.tsx";
import { SandboxStateBadge } from "@/modules/daytona/ui/SandboxStateBadge.tsx";

function Fact({
  label,
  children,
}: {
  label: string;
  children: ComponentChildren;
}) {
  return (
    <div class="min-w-0">
      <dt class="text-[11px] text-ink-400">{label}</dt>
      <dd class="mt-0.5 min-w-0 [overflow-wrap:anywhere] text-[12.5px] text-ink-200">
        {children}
      </dd>
    </div>
  );
}

/** One markup for every width: facts sit in columns when there is room. */
export function SandboxRow({
  sandbox,
  relations,
}: {
  sandbox: Sandbox;
  relations: SandboxRelations;
}) {
  const { format, paths } = useSandboxPresentation();
  const updated = format.time(sandbox.updatedAt);
  return (
    <li class="border-b border-line px-4 py-3 last:border-b-0">
      <div class="flex flex-wrap items-center gap-2">
        <a
          href={paths.sandbox(sandbox.id)}
          class={`inline-flex min-w-0 max-w-full items-center break-all text-[14px] font-medium text-ink-50 hover:underline ${TOUCH_TARGET}`}
        >
          {sandbox.name}
        </a>
        <SandboxStateBadge state={sandbox.state} />
        {!sandbox.managed && (
          <span class="rounded-full border border-line px-2 py-0.5 text-[11px] text-ink-300">
            Read only
          </span>
        )}
      </div>
      <dl class="mt-2 grid grid-cols-2 gap-x-4 gap-y-2 lg:grid-cols-4">
        <Fact label="Image">{sandbox.image || "Default image"}</Fact>
        <Fact label="Size">{format.size(sandbox)}</Fact>
        <Fact label="Owner">{format.owner(sandbox)}</Fact>
        <Fact label="Updated">
          <span title={updated.full}>{updated.text}</span>
        </Fact>
        {sandbox.projectId && (
          <Fact label="Project">
            <SandboxLinkText link={relations.project(sandbox)} />
          </Fact>
        )}
        {sandbox.chatId && (
          <Fact label="Chat">
            <SandboxLinkText link={relations.chat(sandbox)} />
          </Fact>
        )}
      </dl>
      {sandbox.lastError && (
        <p class="mt-2 break-words text-[12.5px] text-accent-red">
          {sandbox.lastError}
        </p>
      )}
    </li>
  );
}
