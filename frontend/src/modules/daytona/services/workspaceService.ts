import { workspaceApi } from "@/modules/daytona/transport/http/workspaceApi.ts";
import { connectTerminal } from "@/modules/daytona/transport/socket/workspaceTerminal.ts";

export const workspaceService = {
  connectTerminal,
  transcript(text: string) {
    const output: string[] = [];
    for (const char of text.replace(
      /\x1b\][^\x07]*(?:\x07|$)|\x1b\[[0-?]*[ -/]*[@-~]|\r/g,
      "",
    )) {
      if (char === "\b") output.pop();
      else output.push(char);
    }
    return output.join("");
  },
  async list(id: string, path: string) {
    const { entries } = await workspaceApi.list(id, path);
    return (entries ?? [])
      .filter(
        (e) =>
          e.name && !e.name.includes("/") && e.name !== "." && e.name !== "..",
      )
      .sort(
        (a, b) =>
          Number(b.isDir) - Number(a.isDir) || a.name.localeCompare(b.name),
      );
  },
  read: workspaceApi.read,
  async write(id: string, path: string, content: string) {
    if (
      content.includes("\0") ||
      new TextEncoder().encode(content).length > 1048576
    )
      throw new Error("Only UTF-8 text up to 1 MiB can be saved.");
    await workspaceApi.write(id, path, content);
  },
  async preview(id: string, port: number) {
    const link = await workspaceApi.preview(id, port);
    if (
      !URL.canParse(link.url) ||
      new URL(link.url).protocol !== "https:" ||
      !Number.isFinite(link.expiresAt) ||
      link.expiresAt <= Date.now()
    )
      throw new Error("No valid private preview link was returned.");
    return link;
  },
};
