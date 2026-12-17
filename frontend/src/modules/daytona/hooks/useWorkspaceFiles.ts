import { useCallback, useEffect, useState } from "preact/hooks";
import { messageOf } from "@/core/errors/messageOf.ts";
import { useLoadedResource } from "@/modules/daytona/hooks/useLoadedResource.ts";
import { workspaceService } from "@/modules/daytona/services/workspaceService.ts";

export function useWorkspaceFiles(id: string) {
  const [path, setPath] = useState("/");
  const [file, setFile] = useState<{ path: string; content: string } | null>(
    null,
  );
  const [draft, setDraft] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const dirty = !!file && draft !== file.content;
  const load = useCallback(() => workspaceService.list(id, path), [id, path]);
  const directory = useLoadedResource(load);
  useEffect(() => {
    if (!dirty) return;
    const warn = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [dirty]);

  async function open(name: string, isDir: boolean) {
    setError("");
    const next =
      name === ".."
        ? path.slice(0, path.lastIndexOf("/")) || "/"
        : (path === "/" ? "" : path) + "/" + name;
    if (isDir) {
      setPath(next);
      return;
    }
    setBusy(true);
    try {
      const { content } = await workspaceService.read(id, next);
      setFile({ path: next, content });
      setDraft(content);
    } catch (cause) {
      setError(messageOf(cause, "Could not open this file."));
    } finally {
      setBusy(false);
    }
  }

  async function save() {
    if (!file || !dirty || busy) return;
    setBusy(true);
    setError("");
    try {
      await workspaceService.write(id, file.path, draft);
      setFile({ ...file, content: draft });
      void directory.reload();
    } catch (cause) {
      setError(messageOf(cause, "Could not save this file."));
    } finally {
      setBusy(false);
    }
  }
  return {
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
    close: () => {
      setFile(null);
      setDraft("");
      setError("");
    },
  };
}
