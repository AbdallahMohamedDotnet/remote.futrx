import { messageOf } from "@/core/errors/messageOf.ts";
import {
  SANDBOX_PAGE_SIZE,
  SANDBOX_POLL_CONCURRENCY,
  SANDBOX_POLL_FAILURE_LIMIT,
} from "@/modules/daytona/constants/daytona.ts";
import type {
  Sandbox,
  SandboxScope,
} from "@/modules/daytona/models/daytona.ts";
import type { SandboxListApi } from "@/modules/daytona/models/daytonaPorts.ts";
import type {
  SandboxListState,
  StateStore,
} from "@/modules/daytona/models/daytonaState.ts";
import { requestOutcomeService } from "@/modules/daytona/services/requestOutcomeService.ts";
import { sandboxListService } from "@/modules/daytona/services/sandboxListService.ts";

/**
 * One mounted sandbox list. A scope change or refresh starts a new
 * generation, and a response from an older one never lands.
 */
export class SandboxListController {
  private readonly api: SandboxListApi;
  private readonly store: StateStore<SandboxListState>;
  private generation = 0;
  private polling = false;
  private failedRounds = 0;

  constructor(api: SandboxListApi, store: StateStore<SandboxListState>) {
    this.api = api;
    this.store = store;
  }

  /** Invalidates everything in flight, for when the view goes away. */
  dispose = (): void => {
    this.generation++;
  };

  setScope = (scope: SandboxScope): Promise<void> => {
    this.generation++;
    this.failedRounds = 0;
    this.store.getState().patch({
      scope,
      sandboxes: [],
      cursor: "",
      loaded: false,
      loadingMore: false,
      error: null,
      pollStopped: false,
    });
    return this.refresh();
  };

  refresh = async (): Promise<void> => {
    const generation = ++this.generation;
    const { scope } = this.store.getState();
    this.store
      .getState()
      .patch({ loading: true, loadingMore: false, error: null });
    try {
      const page = await this.api.list(scope, { limit: SANDBOX_PAGE_SIZE });
      if (generation !== this.generation) return;
      this.failedRounds = 0;
      this.store.getState().patch({
        sandboxes: sandboxListService.append([], page.sandboxes),
        cursor: page.nextCursor ?? "",
        loaded: true,
        pollStopped: false,
      });
    } catch (cause) {
      if (generation !== this.generation) return;
      this.store
        .getState()
        .patch({ error: messageOf(cause, "Could not load sandboxes.") });
    } finally {
      if (generation === this.generation)
        this.store.getState().patch({ loading: false });
    }
  };

  loadMore = async (): Promise<void> => {
    const { cursor, loadingMore, loading, scope } = this.store.getState();
    if (!cursor || loadingMore || loading) return;
    const generation = this.generation;
    this.store.getState().patch({ loadingMore: true, error: null });
    try {
      const page = await this.api.list(scope, {
        limit: SANDBOX_PAGE_SIZE,
        cursor,
      });
      if (generation !== this.generation) return;
      this.store.getState().patch({
        sandboxes: sandboxListService.append(
          this.store.getState().sandboxes,
          page.sandboxes,
        ),
        cursor: page.nextCursor ?? "",
      });
    } catch (cause) {
      if (generation !== this.generation) return;
      this.store
        .getState()
        .patch({ error: messageOf(cause, "Could not load more sandboxes.") });
    } finally {
      if (generation === this.generation)
        this.store.getState().patch({ loadingMore: false });
    }
  };

  /** A sandbox just created goes to the top of the list. */
  add = (sandbox: Sandbox): void => {
    this.store.getState().patch({
      sandboxes: sandboxListService.prepend(
        this.store.getState().sandboxes,
        sandbox,
      ),
    });
  };

  /** Starts live updates again after they gave up. */
  resumePolling = (): void => {
    this.failedRounds = 0;
    this.store.getState().patch({ pollStopped: false });
  };

  /**
   * Refreshes each sandbox still changing state, a few at a time. Rounds never
   * overlap; one that fails entirely counts toward giving up, and a sandbox
   * that no longer exists leaves the list.
   */
  pollRound = async (): Promise<void> => {
    if (this.polling) return;
    const ids = sandboxListService.transitionalIds(
      this.store.getState().sandboxes,
    );
    if (ids.length === 0) return;
    this.polling = true;
    const generation = this.generation;
    let succeeded = 0;
    let failed = 0;
    const queue = [...ids];
    const worker = async () => {
      for (let id = queue.shift(); id; id = queue.shift()) {
        try {
          const sandbox = await this.api.get(id);
          if (generation !== this.generation) return;
          this.store.getState().patch({
            sandboxes: sandboxListService.replace(
              this.store.getState().sandboxes,
              sandbox,
            ),
          });
          succeeded++;
        } catch (cause) {
          if (generation !== this.generation) return;
          if (requestOutcomeService.isNotFound(cause)) {
            this.store.getState().patch({
              sandboxes: sandboxListService.remove(
                this.store.getState().sandboxes,
                id,
              ),
            });
            succeeded++;
          } else failed++;
        }
      }
    };
    try {
      await Promise.all(
        Array.from(
          { length: Math.min(SANDBOX_POLL_CONCURRENCY, ids.length) },
          worker,
        ),
      );
      if (generation !== this.generation) return;
      if (failed > 0 && succeeded === 0) {
        if (++this.failedRounds >= SANDBOX_POLL_FAILURE_LIMIT)
          this.store.getState().patch({ pollStopped: true });
      } else this.failedRounds = 0;
    } finally {
      this.polling = false;
    }
  };
}
