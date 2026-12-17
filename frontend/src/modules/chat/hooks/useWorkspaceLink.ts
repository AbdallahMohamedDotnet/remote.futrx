import { useWorkspaceFilesEnabled } from "@/core/hooks/useWorkspaceFilesEnabled.ts";
import {
  internalPathOpenUrl,
  isWorkspacePath,
} from "@/modules/chat/services/workspaceLinkService.ts";
export type { WorkspaceLinkContext } from "@/modules/chat/services/workspaceLinkService.ts";

interface WorkspaceLink {
  internalPathOpenUrl: typeof internalPathOpenUrl;
  withheld: (href: string) => boolean;
}

const workspaceLink: WorkspaceLink = {
  internalPathOpenUrl,
  /** Whether a link to a workspace path must be shown as plain text. */
  withheld: (): boolean => false,
};

const withheldLink: WorkspaceLink = {
  internalPathOpenUrl: () => null,
  withheld: isWorkspacePath,
};

/**
 * Links to project files. A chat that runs in Daytona has none of this
 * server's files, so its workspace paths never become addresses.
 */
export function useWorkspaceLink(): WorkspaceLink {
  return useWorkspaceFilesEnabled() ? workspaceLink : withheldLink;
}
