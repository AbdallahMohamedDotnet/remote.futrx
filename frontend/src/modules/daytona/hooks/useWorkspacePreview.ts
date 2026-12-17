import { useEffect, useState } from "preact/hooks";
import { messageOf } from "@/core/errors/messageOf.ts";
import type { WorkspacePreview } from "@/modules/daytona/models/workspace.ts";
import { workspaceService } from "@/modules/daytona/services/workspaceService.ts";

export function useWorkspacePreview(id: string) {
  const [port, setPort] = useState("3000");
  const [link, setLink] = useState<WorkspacePreview | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => {
    if (!link) return;
    const timer = setTimeout(() => {
      setLink(null);
      setError("Link expired. Create a new link to continue.");
    }, link.expiresAt - Date.now());
    return () => clearTimeout(timer);
  }, [link]);
  async function create() {
    if (busy) return;
    setBusy(true);
    setLink(null);
    setError("");
    try {
      setLink(await workspaceService.preview(id, Number(port)));
    } catch (cause) {
      setError(messageOf(cause, "Could not create a preview."));
    } finally {
      setBusy(false);
    }
  }
  return {
    port,
    change: (value: string) => {
      setLink(null);
      setError("");
      setPort(value);
    },
    link,
    busy,
    error,
    create,
  };
}
