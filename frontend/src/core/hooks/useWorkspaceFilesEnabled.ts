import { useContext } from "preact/hooks";
import { WorkspaceFilesContext } from "@/core/state/memory/WorkspaceFilesContext.ts";

export function useWorkspaceFilesEnabled(): boolean {
  return useContext(WorkspaceFilesContext);
}
