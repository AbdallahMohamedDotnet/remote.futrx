import { FileText, Folder } from "@/core/ui/icons.tsx";
import { useConfirm } from "@/core/hooks/useConfirm.ts";
import { useWorkspaceFiles } from "@/modules/daytona/hooks/useWorkspaceFiles.ts";
import { DaytonaNotice } from "@/modules/daytona/ui/DaytonaNotice.tsx";

export function WorkspaceFiles({ id }: { id: string }) {
  const {
    directory,
    path,
    file,
    draft,
    setDraft,
    busy,
    dirty,
    error,
    open,
    save,
    close,
  } = useWorkspaceFiles(id);
  const confirm = useConfirm();
  return (
    <div class="space-y-2">
      <div class="flex flex-wrap items-center gap-2">
        {file ? (
          <button
            class="btn btn-secondary min-h-10"
            disabled={busy}
            onClick={async () => {
              if (
                !dirty ||
                (await confirm({
                  title: "Discard changes?",
                  message: "Your edits to this file will be lost.",
                  confirmLabel: "Discard",
                  tone: "neutral",
                }))
              )
                close();
            }}
          >
            Back to files
          </button>
        ) : (
          path !== "/" && (
            <button
              class="btn btn-secondary min-h-10"
              disabled={busy || directory.loading}
              onClick={() => void open("..", true)}
            >
              Up
            </button>
          )
        )}
        <code class="min-w-0 flex-1 break-all">{file?.path ?? path}</code>
        {file ? (
          <button
            class="btn btn-primary min-h-10"
            disabled={!dirty || busy}
            onClick={() => void save()}
          >
            {busy ? "Saving…" : "Save"}
          </button>
        ) : (
          <button
            class="btn btn-secondary min-h-10"
            disabled={busy || directory.loading}
            onClick={() => void directory.reload()}
          >
            Refresh
          </button>
        )}
      </div>
      {error && <DaytonaNotice tone="error">{error}</DaytonaNotice>}
      {file ? (
        <>
          <textarea
            aria-label="File contents"
            class="h-64 w-full rounded-lg border border-line bg-tint p-3 font-mono text-[13px] text-ink-50"
            spellcheck={false}
            readOnly={busy}
            value={draft}
            onInput={(e) => setDraft(e.currentTarget.value)}
          />
          <p role="status" class="text-ink-300">
            {dirty ? "Unsaved changes" : "Up to date"} · UTF-8 text up to 1 MiB
          </p>
        </>
      ) : directory.loading ? (
        <p role="status">Loading files…</p>
      ) : directory.error ? (
        <DaytonaNotice tone="error">{directory.error}</DaytonaNotice>
      ) : (
        <>
          {busy && <p role="status">Opening file…</p>}
          <div class="max-h-72 divide-y divide-line overflow-y-auto">
            {directory.data?.length ? (
              directory.data.map((entry) => {
                const Icon = entry.isDir ? Folder : FileText;
                return (
                  <button
                    key={entry.name}
                    class="flex min-h-10 w-full items-center gap-2 px-1 text-left hover:bg-tint"
                    disabled={busy}
                    onClick={() => void open(entry.name, entry.isDir)}
                  >
                    <Icon
                      class={`h-4 w-4 shrink-0 ${entry.isDir ? "text-accent-blue" : "text-ink-400"}`}
                    />
                    <span class="flex-1 break-all">{entry.name}</span>
                    <span class="text-xs text-ink-400">
                      {entry.isDir
                        ? "Folder"
                        : entry.size.toLocaleString() + " B"}
                    </span>
                  </button>
                );
              })
            ) : (
              <p class="py-3 text-ink-300">Empty folder</p>
            )}
          </div>
        </>
      )}
    </div>
  );
}
