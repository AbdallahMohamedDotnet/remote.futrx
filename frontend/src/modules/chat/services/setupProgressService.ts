import type { ChatEvent } from "@/modules/chat/models/chat.ts";
import type {
  ChatMessageBlock,
  SetupBlock,
  SetupStepId,
} from "@/modules/chat/models/chatMessage.ts";

const LABELS: Record<SetupStepId, string> = {
  creating: "Creating the sandbox",
  starting: "Starting the sandbox",
  resuming: "Resuming the sandbox",
  cloning: "Cloning the repository",
  installing: "Installing the agent",
  ready: "Sandbox ready",
};

export type SetupStepState = "done" | "current" | "stopped";

export interface SetupStepView {
  step: SetupStepId;
  label: string;
  detail?: string;
  state: SetupStepState;
}

export interface SetupView {
  steps: SetupStepView[];
  ready: boolean;
  /** One quiet line once the sandbox is ready; the steps stay behind it. */
  summary: string;
}

class SetupProgressService {
  private isStep(value: unknown): value is SetupStepId {
    return typeof value === "string" && Object.hasOwn(LABELS, value);
  }

  /**
   * Folds one setup event into the blocks. Events next to each other share a
   * block; a step this version does not know is skipped, never shown blank.
   */
  append(
    blocks: ChatMessageBlock[],
    event: Extract<ChatEvent, { type: "system" }>,
  ): ChatMessageBlock[] {
    const step = event.data?.step;
    if (!this.isStep(step)) return blocks;
    const detail =
      typeof event.data?.detail === "string" && event.data.detail
        ? event.data.detail
        : undefined;
    const sandboxId =
      typeof event.data?.sandboxId === "string" && event.data.sandboxId
        ? event.data.sandboxId
        : undefined;
    const entry = { step, ...(detail ? { detail } : {}) };
    const last = blocks.at(-1);
    if (last?.type === "setup" && !this.hasReady(last)) {
      const steps = last.steps.slice();
      if (steps.at(-1)?.step === step) steps[steps.length - 1] = entry;
      else steps.push(entry);
      const next: SetupBlock = {
        ...last,
        steps,
        ...(sandboxId ? { sandboxId } : {}),
      };
      return [...blocks.slice(0, -1), next];
    }
    return [
      ...blocks,
      {
        type: "setup",
        steps: [entry],
        t: event.t,
        ...(sandboxId ? { sandboxId } : {}),
      },
    ];
  }

  hasReady(block: SetupBlock): boolean {
    return block.steps.some((entry) => entry.step === "ready");
  }

  /**
   * What the block shows. Only the last block of a run still in progress can
   * be working; any other block that never reached ready was cut short and
   * shows as stopped rather than spinning for ever.
   */
  view(block: SetupBlock, working: boolean): SetupView {
    const ready = this.hasReady(block);
    const steps = block.steps.map((entry, index): SetupStepView => {
      const last = index === block.steps.length - 1;
      const state: SetupStepState =
        entry.step === "ready" || !last
          ? "done"
          : working
            ? "current"
            : "stopped";
      return {
        step: entry.step,
        label: LABELS[entry.step],
        detail: entry.detail,
        state,
      };
    });
    return { steps, ready, summary: LABELS.ready };
  }

  /** The sandbox the newest setup event named, if any. */
  latestSandboxId(blocks: ChatMessageBlock[]): string | undefined {
    for (let index = blocks.length - 1; index >= 0; index--) {
      const block = blocks[index];
      if (block.type === "setup" && block.sandboxId) return block.sandboxId;
    }
    return undefined;
  }
}

export const setupProgressService = new SetupProgressService();
