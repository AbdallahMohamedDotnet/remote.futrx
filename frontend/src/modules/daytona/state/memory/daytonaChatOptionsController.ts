import { messageOf } from "@/core/errors/messageOf.ts";
import type { DaytonaChatOptionsApi } from "@/modules/daytona/models/daytonaPorts.ts";
import type {
  DaytonaChatOptionsState,
  StateStore,
} from "@/modules/daytona/models/daytonaState.ts";

/**
 * What one project's chats can start in Daytona. Only the latest read may
 * publish, and a failed read keeps what an earlier one found, so "Check again"
 * never empties a panel that is open.
 */
export class DaytonaChatOptionsController {
  private readonly api: DaytonaChatOptionsApi;
  private readonly store: StateStore<DaytonaChatOptionsState>;
  private readonly projectId: string;
  private sequence = 0;

  constructor(
    api: DaytonaChatOptionsApi,
    store: StateStore<DaytonaChatOptionsState>,
    projectId: string,
  ) {
    this.api = api;
    this.store = store;
    this.projectId = projectId;
  }

  dispose = (): void => {
    this.sequence++;
  };

  load = async (): Promise<void> => {
    const sequence = ++this.sequence;
    this.store.getState().patch({ loading: true, error: null });
    try {
      const options = await this.api.chatOptions(this.projectId);
      if (sequence === this.sequence)
        this.store.getState().patch({ options, loading: false });
    } catch (cause) {
      if (sequence === this.sequence)
        this.store.getState().patch({
          loading: false,
          error: messageOf(cause, "Could not check Daytona."),
        });
    }
  };
}
