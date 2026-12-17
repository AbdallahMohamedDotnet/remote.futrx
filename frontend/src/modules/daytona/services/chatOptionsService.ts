import type {
  DaytonaChatOptions,
  DaytonaChatProvider,
  DaytonaChatRepository,
} from "@/modules/daytona/models/daytona.ts";

const KEY_LABELS: Record<string, string> = {
  claude: "Anthropic",
  codex: "OpenAI",
};

export interface RepositoryNotice {
  tone: "error" | "warning";
  text: string;
}

class ChatOptionsService {
  available(options: DaytonaChatOptions): DaytonaChatProvider[] {
    return options.providers.filter((provider) => provider.available);
  }

  unavailable(options: DaytonaChatOptions): DaytonaChatProvider[] {
    return options.providers.filter((provider) => !provider.available);
  }

  /** The chosen agent while it can run in Daytona, else the saved one, else the first. */
  effectiveProvider(
    options: DaytonaChatOptions,
    chosen: string | null,
    saved: string,
  ): string | null {
    const usable = this.available(options).map((provider) => provider.id);
    if (chosen && usable.includes(chosen)) return chosen;
    if (usable.includes(saved)) return saved;
    return usable[0] ?? null;
  }

  /** The shared key a chat of this agent spends. */
  keySentence(provider: string | null): string {
    const label = provider ? KEY_LABELS[provider] : undefined;
    return `Runs on the shared ${label ? `${label} ` : ""}key an administrator saved. Everything this chat uses is charged to that key.`;
  }

  secretsSentence(sends: boolean): string {
    return sends
      ? "This project's secrets are sent to the sandbox. The agent and anything it runs there can read them."
      : "This project's secrets are not sent.";
  }

  shortCommit(commit: string): string {
    return commit.slice(0, 7);
  }

  /** A problem blocks Start; what is local only is a warning that names it. */
  repositoryNotice(repository: DaytonaChatRepository): RepositoryNotice | null {
    if (repository.problem) return { tone: "error", text: repository.problem };
    const missing = [
      repository.dirty && "changes that are not committed",
      repository.unpushed && "commits that are not pushed",
    ].filter(Boolean);
    if (missing.length === 0) return null;
    return {
      tone: "warning",
      text: `This project has ${missing.join(" and ")}. The sandbox starts from pushed code, so it will not have them. Commit and push first if the agent needs them.`,
    };
  }

  /** Why Start is disabled, or null when it can go. */
  startBlock(
    options: DaytonaChatOptions,
    provider: string | null,
  ): string | null {
    if (!options.available)
      return options.reason || "Daytona is not available for this project.";
    if (!provider) return "No agent can run in Daytona.";
    if (options.repository.problem) return options.repository.problem;
    return null;
  }
}

export const chatOptionsService = new ChatOptionsService();
