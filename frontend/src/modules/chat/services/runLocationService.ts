import type { ChatMeta } from "@/modules/chat/models/chat.ts";
import { daytonaPathService } from "@/core/services/daytonaPathService.ts";

export const DAYTONA_ATTACH_REASON =
  "Files cannot be attached to a chat in Daytona yet.";
export const DAYTONA_FORK_REASON = "Chats in Daytona cannot be forked yet";

/** What a chat may use, by where its agent runs. */
export interface RunLocationRules {
  daytona: boolean;
  /** Application drawers, the surfaces launcher and header actions. */
  applicationSurfaces: boolean;
  /** Application actions in the composer. */
  composerExtensions: boolean;
  skills: boolean;
  /** Why attaching is off, or null when it is on. */
  attachReason: string | null;
  /** Another provider or account; a Daytona chat runs on one shared key. */
  agentSwitching: boolean;
  /** Whether a change is also saved as the default for new chats. */
  rememberChoices: boolean;
  /** Links, images and downloads of this server's copy of the project. */
  workspaceFiles: boolean;
  /** Telling applications the project folder may have changed. */
  projectFolderEvents: boolean;
  forkReason: string | null;
  /** The sandbox's page in Settings, once the chat has one. */
  sandboxPath: string | null;
}

const ORDINARY: RunLocationRules = {
  daytona: false,
  applicationSurfaces: true,
  composerExtensions: true,
  skills: true,
  attachReason: null,
  agentSwitching: true,
  rememberChoices: true,
  workspaceFiles: true,
  projectFolderEvents: true,
  forkReason: null,
  sandboxPath: null,
};

export const DAYTONA_DELETE_NOTE =
  "Its Daytona sandbox is not deleted and may keep costing money. Delete it under Settings > Daytona.";

/** The one place that says how a chat in Daytona differs from any other. */
export const runLocationService = {
  rules(chat: Pick<ChatMeta, "runLocation" | "sandboxId">): RunLocationRules {
    if (chat.runLocation !== "daytona") return ORDINARY;
    return {
      daytona: true,
      applicationSurfaces: false,
      composerExtensions: false,
      skills: false,
      attachReason: DAYTONA_ATTACH_REASON,
      agentSwitching: false,
      rememberChoices: false,
      workspaceFiles: false,
      projectFolderEvents: false,
      forkReason: DAYTONA_FORK_REASON,
      sandboxPath: chat.sandboxId
        ? daytonaPathService.sandbox(chat.sandboxId)
        : null,
    };
  },

  /** What deleting this chat leaves behind, or null when it leaves nothing. */
  deleteNote(chat: Pick<ChatMeta, "runLocation" | "sandboxId">): string | null {
    return chat.runLocation === "daytona" && chat.sandboxId
      ? DAYTONA_DELETE_NOTE
      : null;
  },
};
