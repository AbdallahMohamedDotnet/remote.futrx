import { relativeTimeService } from "@/modules/workspace/services/relativeTimeService.ts";
import type { Sandbox } from "@/modules/daytona/models/daytona.ts";
import type {
  ChatReference,
  ProjectReference,
} from "@/modules/daytona/models/daytonaViews.ts";

const SHORT_ID_LENGTH = 8;
const USD = new Intl.NumberFormat(undefined, {
  style: "currency",
  currency: "USD",
});

class SandboxFormatService {
  /** At most one decimal and no trailing zero: 2, 0.5, 1.3. */
  number(value: number): string {
    return String(Number(value.toFixed(1)));
  }

  size(sandbox: Pick<Sandbox, "cpu" | "memoryGiB" | "diskGiB">): string {
    return `${this.number(sandbox.cpu)} CPU · ${this.number(sandbox.memoryGiB)} GiB · ${this.number(sandbox.diskGiB)} GiB disk`;
  }

  owner(sandbox: Pick<Sandbox, "owned" | "ownerEmail" | "managed">): string {
    if (sandbox.owned) return "You";
    if (sandbox.ownerEmail) return sandbox.ownerEmail;
    return sandbox.managed ? "Unknown owner" : "Not created by Remote";
  }

  shortId(id: string): string {
    return id.slice(0, SHORT_ID_LENGTH);
  }

  /** A project name when the viewer can see the project, else a short id. */
  project(projectId: string, projects: ProjectReference[]): ProjectReference {
    const known = projects.find((project) => project.id === projectId);
    return (
      known ?? { id: projectId, name: `Project ${this.shortId(projectId)}` }
    );
  }

  chat(
    chatId: string,
    chats: ChatReference[],
  ): { label: string; known: boolean } {
    const known = chats.find((chat) => chat.id === chatId);
    return known
      ? { label: known.title || `Chat ${this.shortId(chatId)}`, known: true }
      : { label: `Chat ${this.shortId(chatId)}`, known: false };
  }

  /** Relative age for reading, absolute time for the tooltip. */
  time(ms: number | undefined, now = Date.now()) {
    if (!ms || ms < 0) return { text: "Unknown", full: "" };
    return {
      text: relativeTimeService.ago(ms, now),
      full: new Date(ms).toLocaleString(),
    };
  }

  dateTime(ms: number | undefined): string {
    return ms && ms > 0 ? new Date(ms).toLocaleString() : "";
  }

  date(ms: number | undefined): string {
    return ms && ms > 0 ? new Date(ms).toLocaleDateString() : "";
  }

  /** The contract carries no currency; Daytona bills in US dollars. */
  money(cents: number): string {
    return USD.format(cents / 100);
  }
}

export const sandboxFormatService = new SandboxFormatService();
