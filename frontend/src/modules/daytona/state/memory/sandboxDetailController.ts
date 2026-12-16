import { messageOf } from "@/core/errors/messageOf.ts";
import { SANDBOX_POLL_FAILURE_LIMIT } from "@/modules/daytona/constants/daytona.ts";
import type { SandboxAction } from "@/modules/daytona/models/daytona.ts";
import type { SandboxDetailApi } from "@/modules/daytona/models/daytonaPorts.ts";
import type {
  SandboxDetailState,
  StateStore,
} from "@/modules/daytona/models/daytonaState.ts";
import type { DeleteResult } from "@/modules/daytona/models/daytonaViews.ts";
import { requestOutcomeService } from "@/modules/daytona/services/requestOutcomeService.ts";
import { sandboxStateService } from "@/modules/daytona/services/sandboxStateService.ts";

type Fetched = "applied" | "stale" | "notFound" | { failed: string };

/**
 * One sandbox page. The generation changes with the id; the epoch changes
 * whenever an action starts or ends, so a read that began before an action
 * finished can never overwrite the action's answer.
 */
export class SandboxDetailController {
  private readonly api: SandboxDetailApi;
  private readonly store: StateStore<SandboxDetailState>;
  private id = "";
  private generation = 0;
  private epoch = 0;
  private polling = false;
  private failedRounds = 0;

  constructor(api: SandboxDetailApi, store: StateStore<SandboxDetailState>) {
    this.api = api;
    this.store = store;
  }

  /** Called when the page goes away: nothing in flight may land or navigate. */
  dispose = (): void => {
    this.id = "";
    this.generation++;
    this.epoch++;
  };

  /** Whether the page for this sandbox is still the one being shown. */
  isCurrent = (id: string): boolean => this.id === id;

  /** Starts on another sandbox: nothing from the previous one survives. */
  open = async (id: string): Promise<void> => {
    this.id = id;
    this.generation++;
    this.epoch++;
    this.failedRounds = 0;
    this.store.getState().patch({
      sandbox: null,
      loading: true,
      error: null,
      notFound: false,
      pending: null,
      actionError: null,
      pollStopped: false,
    });
    await this.load();
  };

  /** Reads the sandbox and shows the failure, for first load and Retry. */
  load = async (): Promise<void> => {
    const generation = this.generation;
    this.store.getState().patch({ loading: true, error: null });
    const result = await this.fetch();
    if (generation !== this.generation) return;
    this.store.getState().patch({
      loading: false,
      error: typeof result === "object" ? result.failed : null,
    });
  };

  private async fetch(): Promise<Fetched> {
    const { generation, epoch, id } = this;
    try {
      const sandbox = await this.api.get(id);
      if (this.isStale(generation, epoch)) return "stale";
      this.store.getState().patch({ sandbox, notFound: false });
      return "applied";
    } catch (cause) {
      if (this.isStale(generation, epoch)) return "stale";
      if (requestOutcomeService.isNotFound(cause)) {
        this.store.getState().patch({ sandbox: null, notFound: true });
        return "notFound";
      }
      return { failed: messageOf(cause, "Could not load the sandbox.") };
    }
  }

  private isStale(generation: number, epoch: number): boolean {
    return (
      generation !== this.generation ||
      epoch !== this.epoch ||
      this.store.getState().pending !== null
    );
  }

  run = async (action: Exclude<SandboxAction, "delete">): Promise<void> => {
    if (this.store.getState().pending) return;
    const { generation, id } = this;
    this.epoch++;
    this.store.getState().patch({ pending: action, actionError: null });
    let failed = false;
    try {
      const sandbox = await this.api.act(id, action);
      if (generation !== this.generation) return;
      this.store.getState().patch({ sandbox });
    } catch (cause) {
      if (generation !== this.generation) return;
      failed = true;
      this.store.getState().patch({
        actionError: messageOf(cause, `Could not ${action} the sandbox.`),
      });
    } finally {
      if (generation === this.generation) {
        this.epoch++;
        this.store.getState().patch({ pending: null });
      }
    }
    // The sandbox may have changed under the failed request, for example 409.
    if (failed && generation === this.generation) await this.fetch();
  };

  remove = async (): Promise<DeleteResult> => {
    if (this.store.getState().pending)
      return { kind: "failed", message: "Another action is still running." };
    const { generation, id } = this;
    this.epoch++;
    this.store.getState().patch({ pending: "delete", actionError: null });
    let result: DeleteResult = { kind: "deleted" };
    try {
      await this.api.remove(id);
    } catch (cause) {
      // Already gone is what the user wanted.
      if (requestOutcomeService.isNotFound(cause)) result = { kind: "deleted" };
      else if (requestOutcomeService.isUnconfirmed(cause))
        result = { kind: "unconfirmed" };
      else
        result = {
          kind: "failed",
          message: messageOf(cause, "Could not delete the sandbox."),
        };
    }
    if (generation !== this.generation) return result;
    this.epoch++;
    this.store.getState().patch({ pending: null });
    if (result.kind === "unconfirmed") {
      this.store.getState().patch({
        actionError:
          "Daytona did not confirm the deletion. It may still be in progress.",
      });
    }
    // The sandbox may have changed under the failed request, for example 409.
    if (result.kind !== "deleted") await this.fetch();
    return result;
  };

  resumePolling = (): void => {
    this.failedRounds = 0;
    this.store.getState().patch({ pollStopped: false });
  };

  /** One live read; a lost sandbox shows as missing, other failures only count. */
  pollRound = async (): Promise<void> => {
    const { sandbox, pending } = this.store.getState();
    if (this.polling || pending || !sandbox) return;
    if (!sandboxStateService.isTransitional(sandbox.state)) return;
    this.polling = true;
    const generation = this.generation;
    try {
      const result = await this.fetch();
      if (generation !== this.generation || result === "stale") return;
      if (typeof result === "object") {
        if (++this.failedRounds >= SANDBOX_POLL_FAILURE_LIMIT)
          this.store.getState().patch({ pollStopped: true });
      } else this.failedRounds = 0;
    } finally {
      this.polling = false;
    }
  };
}
