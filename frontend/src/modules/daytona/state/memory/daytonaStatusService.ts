import { messageOf } from "@/core/errors/messageOf.ts";
import type { DaytonaStatusApi } from "@/modules/daytona/models/daytonaPorts.ts";
import type {
  DaytonaStatusState,
  StateStore,
} from "@/modules/daytona/models/daytonaState.ts";

/**
 * Loads the one shared Daytona status. A failed load keeps whatever status was
 * known and records the error, so "could not ask" never reads as "off".
 */
export class DaytonaStatusService {
  private readonly api: DaytonaStatusApi;
  private readonly store: StateStore<DaytonaStatusState>;
  private sequence = 0;
  private inflight: Promise<void> | null = null;

  constructor(api: DaytonaStatusApi, store: StateStore<DaytonaStatusState>) {
    this.api = api;
    this.store = store;
  }

  /** Shares a load already under way, so several callers cost one request. */
  load = (): Promise<void> => this.inflight ?? this.run();

  /** Starts a new load that supersedes any under way: use after a change. */
  reload = (): Promise<void> => this.run();

  private run(): Promise<void> {
    const sequence = ++this.sequence;
    this.store.getState().patch({ loading: true, error: null });
    const request = (async () => {
      try {
        const status = await this.api.status();
        if (sequence === this.sequence)
          this.store.getState().patch({ status, error: null });
      } catch (cause) {
        if (sequence === this.sequence)
          this.store.getState().patch({
            error: messageOf(cause, "Could not load Daytona status."),
          });
      } finally {
        if (sequence === this.sequence) {
          this.store.getState().patch({ loading: false });
          this.inflight = null;
        }
      }
    })();
    this.inflight = request;
    return request;
  }
}
