import { API_ROUTES } from "@/core/constants/routes.ts";
import { requestJson } from "@/core/transport/http/apiRequest.ts";
import type {
  WorkspaceEntry,
  WorkspacePreview,
} from "@/modules/daytona/models/workspace.ts";

const route = API_ROUTES.daytona.workspace;
const file = (id: string, path: string) =>
  route(id, "file") + "?path=" + encodeURIComponent(path);

export const workspaceApi = {
  list: (id: string, path: string) =>
    requestJson<{ entries: WorkspaceEntry[] | null }>(
      "GET",
      route(id, "files") + "?path=" + encodeURIComponent(path),
    ),
  read: (id: string, path: string) =>
    requestJson<{ content: string }>("GET", file(id, path)),
  write: (id: string, path: string, content: string) =>
    requestJson<void>("PUT", file(id, path), { content }),
  preview: (id: string, port: number) =>
    requestJson<WorkspacePreview>("POST", route(id, "ports"), { port }),
};
