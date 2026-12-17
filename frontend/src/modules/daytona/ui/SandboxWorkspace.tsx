import { useState } from "preact/hooks";
import { ExternalLink, Folder, Terminal } from "@/core/ui/icons.tsx";
import { useWorkspacePreview } from "@/modules/daytona/hooks/useWorkspacePreview.ts";
import { WorkspaceFiles } from "@/modules/daytona/ui/WorkspaceFiles.tsx";
import { WorkspaceTerminal } from "@/modules/daytona/ui/WorkspaceTerminal.tsx";
import { DaytonaNotice } from "@/modules/daytona/ui/DaytonaNotice.tsx";

function PrivatePreview({ id }: { id: string }) {
  const { port, change, link, busy, error, create } = useWorkspacePreview(id);
  return (
    <form
      class="space-y-3"
      onSubmit={(e) => {
        e.preventDefault();
        void create();
      }}
    >
      <p class="text-ink-300">
        Enter the port of a running app. Anyone with the link can open it for 60
        seconds. Keep it private.
      </p>
      <div class="flex flex-wrap items-center gap-2">
        <label class="flex items-center gap-2">
          Port
          <input
            type="number"
            class="min-h-10 w-24 rounded-lg border border-line bg-tint px-2 font-mono"
            min={1}
            max={65535}
            required
            value={port}
            disabled={busy}
            onInput={(e) => change(e.currentTarget.value)}
          />
        </label>
        <button class="btn btn-secondary min-h-10" disabled={busy}>
          {busy ? "Creating…" : "Create link"}
        </button>
        {link && (
          <a
            class="btn btn-primary min-h-10"
            href={link.url}
            target="_blank"
            rel="noopener noreferrer"
            onClick={(e) => {
              if (Date.now() >= link.expiresAt) e.preventDefault();
            }}
          >
            Open preview <ExternalLink class="h-4 w-4" />
          </a>
        )}
      </div>
      {error && <DaytonaNotice tone="warning">{error}</DaytonaNotice>}
    </form>
  );
}

const tools = [
  ["Files", Folder],
  ["Terminal", Terminal],
  ["Preview", ExternalLink],
] as const;

export function SandboxWorkspace({ id }: { id: string }) {
  const [active, setActive] = useState("");
  const [files, setFiles] = useState(false);
  return (
    <section
      aria-label="Sandbox workspace"
      class="min-w-0 overflow-hidden rounded-card border border-line bg-surface text-[13px] text-ink-100"
    >
      <div class="flex flex-wrap px-1">
        {tools.map(([name, Icon]) => (
          <button
            key={name}
            class={`flex min-h-11 flex-1 items-center justify-center gap-1.5 border-b-2 px-2 ${active === name ? "border-accent-blue text-accent-blue" : "border-transparent text-ink-200 hover:bg-tint"}`}
            aria-expanded={active === name}
            onClick={() => {
              if (name === "Files") setFiles(true);
              setActive(active === name ? "" : name);
            }}
          >
            <Icon class="h-4 w-4" />
            {name}
          </button>
        ))}
      </div>
      <div hidden={!active} class="border-t border-line p-3">
        {files && (
          <div hidden={active !== "Files"}>
            <WorkspaceFiles id={id} />
          </div>
        )}
        {active === "Terminal" && <WorkspaceTerminal id={id} />}
        {active === "Preview" && <PrivatePreview id={id} />}
      </div>
    </section>
  );
}
