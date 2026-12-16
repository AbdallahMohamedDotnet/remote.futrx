import { useMemo } from "preact/hooks";
import { useWorkspaceContext } from "@/modules/workspace/hooks/useWorkspaceContext.ts";
import {
  chatPath,
  projectSettingsPath,
} from "@/modules/workspace/services/workspaceNavigation.ts";
import { sandboxFormatService } from "@/modules/daytona/services/sandboxFormatService.ts";
import type { SandboxRelations } from "@/modules/daytona/models/daytonaViews.ts";

/** Names and links for a sandbox's project and chat, as this viewer can see them. */
export function useSandboxRelations(): SandboxRelations & {
  projects: { id: string; name: string }[];
} {
  const { projects, chats } = useWorkspaceContext();
  return useMemo(() => {
    const refs = projects.map(({ id, name }) => ({ id, name }));
    const chatRefs = chats.map(({ id, title }) => ({ id, title }));
    return {
      projects: refs,
      project: (sandbox) => {
        if (!sandbox.projectId) return null;
        const project = sandboxFormatService.project(sandbox.projectId, refs);
        const known = refs.some((item) => item.id === sandbox.projectId);
        return {
          label: project.name,
          href: known
            ? projectSettingsPath(sandbox.projectId, "info")
            : undefined,
        };
      },
      chat: (sandbox) => {
        if (!sandbox.chatId) return null;
        const chat = sandboxFormatService.chat(sandbox.chatId, chatRefs);
        return {
          label: chat.label,
          href: chat.known ? chatPath(sandbox.chatId) : undefined,
        };
      },
      projectName: (sandbox) =>
        sandbox.projectId
          ? sandboxFormatService.project(sandbox.projectId, refs).name
          : "",
    };
  }, [projects, chats]);
}
