import type { ComponentChildren } from "preact";
import { WorkspaceFilesContext } from "@/core/state/memory/WorkspaceFilesContext.ts";

/** Marks whether the chat below may link to this server's project files. */
export function WorkspaceFilesScope({
  enabled,
  children,
}: {
  enabled: boolean;
  children: ComponentChildren;
}) {
  return (
    <WorkspaceFilesContext.Provider value={enabled}>
      {children}
    </WorkspaceFilesContext.Provider>
  );
}
