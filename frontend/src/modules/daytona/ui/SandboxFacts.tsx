import type { ComponentChildren } from "preact";
import type { Sandbox } from "@/modules/daytona/models/daytona.ts";
import type { SandboxRelations } from "@/modules/daytona/models/daytonaViews.ts";
import { useSandboxPresentation } from "@/modules/daytona/hooks/useSandboxPresentation.ts";
import { SandboxLinkText } from "@/modules/daytona/ui/SandboxLinks.tsx";

function Row({
  label,
  wide = false,
  children,
}: {
  label: string;
  /** Spans both columns. */
  wide?: boolean;
  children: ComponentChildren;
}) {
  return (
    <div
      class={`min-w-0 border-b border-line px-4 py-3 last:border-b-0 ${wide ? "sm:col-span-2" : "sm:odd:border-r"}`}
    >
      <dt class="text-[10.5px] uppercase tracking-wide text-ink-400">
        {label}
      </dt>
      <dd class="mt-1 break-words text-[12.5px] text-ink-100">{children}</dd>
    </div>
  );
}

/** The facts about one sandbox; other detail sections can sit beside it. */
export function SandboxFacts({
  sandbox,
  relations,
}: {
  sandbox: Sandbox;
  relations: SandboxRelations;
}) {
  const { format } = useSandboxPresentation();
  const created = format.time(sandbox.createdAt);
  const updated = format.time(sandbox.updatedAt);
  return (
    <dl class="grid overflow-hidden rounded-card border border-line bg-surface sm:grid-cols-2">
      <Row label="Image">{sandbox.image || "Default image"}</Row>
      <Row label="Size">{format.size(sandbox)}</Row>
      <Row label="Region">{sandbox.region || "Unknown"}</Row>
      <Row label="Owner">{format.owner(sandbox)}</Row>
      <Row label="Project">
        <SandboxLinkText link={relations.project(sandbox)} />
      </Row>
      <Row label="Chat">
        <SandboxLinkText link={relations.chat(sandbox)} />
      </Row>
      <Row label="Created">
        <span title={created.full}>{created.text}</span>
      </Row>
      <Row label="Updated">
        <span title={updated.full}>{updated.text}</span>
      </Row>
      <Row label="Id" wide>
        <span class="break-all font-mono">{sandbox.id}</span>
      </Row>
    </dl>
  );
}
