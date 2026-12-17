import { messageOf } from "@/core/errors/messageOf.ts";
import type {
  DaytonaConnectionInput,
  DaytonaLimits,
  ModelKeyProvider,
  SshHostKeyConfirmation,
} from "@/modules/daytona/models/daytona.ts";
import type { DaytonaConnectionApi } from "@/modules/daytona/models/daytonaPorts.ts";
import type {
  ConnectionSection,
  DaytonaConnectionState,
  StateStore,
} from "@/modules/daytona/models/daytonaState.ts";

/**
 * The connection page: the saved connection, the saved limits and the images
 * the project offers. Drafts live in the form, never here, so saving one form
 * cannot reset another. The API key passes through and is never kept.
 */
export class DaytonaConnectionController {
  private readonly api: DaytonaConnectionApi;
  private readonly store: StateStore<DaytonaConnectionState>;
  private readonly onChanged: () => void;
  private generation = 0;

  constructor(
    api: DaytonaConnectionApi,
    store: StateStore<DaytonaConnectionState>,
    onChanged: () => void,
  ) {
    this.api = api;
    this.store = store;
    this.onChanged = onChanged;
  }

  dispose = (): void => {
    this.generation++;
  };

  load = async (): Promise<void> => {
    const generation = ++this.generation;
    this.store.getState().patch({ loading: true, error: null });
    try {
      const connection = await this.api.connection();
      if (generation !== this.generation) return;
      this.store.getState().patch({ connection });
      try {
        if (connection.keySet) await this.loadLimits(generation);
        else this.store.getState().patch({ limits: null, imageNames: null });
      } catch (cause) {
        if (generation !== this.generation) return;
        this.store
          .getState()
          .patch({ error: messageOf(cause, "Could not load the limits.") });
      }
    } catch (cause) {
      if (generation !== this.generation) return;
      this.store
        .getState()
        .patch({ error: messageOf(cause, "Could not load the connection.") });
    } finally {
      if (generation === this.generation)
        this.store.getState().patch({ loading: false });
    }
  };

  /** The images only feed shortcuts, so a failure to read them is ignored. */
  private async loadLimits(generation: number): Promise<void> {
    const [limits, images] = await Promise.all([
      this.api.limits(),
      this.api.images().catch(() => null),
    ]);
    if (generation !== this.generation) return;
    this.store.getState().patch({
      limits,
      imageNames: images ? images.images.map((image) => image.name) : null,
    });
  }

  private begin(section: ConnectionSection, row?: string): boolean {
    if (this.store.getState().saving) return false;
    const { errors, rowErrors } = this.store.getState();
    const nextRowErrors = { ...rowErrors };
    if (row) delete nextRowErrors[row];
    this.store.getState().patch({
      saving: section,
      activeRow: row ?? null,
      errors: { ...errors, [section]: undefined },
      rowErrors: nextRowErrors,
      notice: null,
      remainingSecrets: [],
    });
    return true;
  }

  private fail(section: ConnectionSection, cause: unknown, fallback: string) {
    const { errors } = this.store.getState();
    this.store.getState().patch({
      saving: null,
      errors: { ...errors, [section]: messageOf(cause, fallback) },
    });
  }

  /** True when saved, so the form can drop the key it held. */
  saveConnection = async (input: DaytonaConnectionInput): Promise<boolean> => {
    if (!this.begin("connection")) return false;
    const generation = this.generation;
    try {
      const connection = await this.api.saveConnection(input);
      if (generation !== this.generation) return true;
      this.store.getState().patch({ connection, test: null, error: null });
      // A new key can belong to another Daytona project, with other images
      // and limits, so both are read again.
      if (connection.keySet) {
        try {
          await this.loadLimits(generation);
        } catch (cause) {
          if (generation === this.generation)
            this.store.getState().patch({
              error: messageOf(cause, "Could not load the limits."),
            });
        }
        if (generation !== this.generation) return true;
      }
      this.store.getState().patch({
        saving: null,
        notice: { section: "connection", text: "Connection saved." },
      });
      this.onChanged();
      return true;
    } catch (cause) {
      if (generation === this.generation)
        this.fail("connection", cause, "Could not save the connection.");
      return false;
    }
  };

  disconnect = async (): Promise<void> => {
    if (!this.begin("disconnect")) return;
    const generation = this.generation;
    let remainingSecrets: string[];
    try {
      remainingSecrets = await this.api.deleteConnection();
    } catch (cause) {
      if (generation === this.generation)
        this.fail("disconnect", cause, "Could not disconnect.");
      return;
    }
    if (generation !== this.generation) return;
    this.store
      .getState()
      .patch({ limits: null, imageNames: null, test: null, error: null });
    this.onChanged();
    // The disconnect is done; only the fresh read can still fail, and that is
    // a load problem with its own Retry.
    try {
      const connection = await this.api.connection();
      if (generation !== this.generation) return;
      this.store.getState().patch({ connection });
    } catch (cause) {
      if (generation !== this.generation) return;
      this.store.getState().patch({
        connection: null,
        error: messageOf(cause, "Could not load the connection."),
      });
    }
    this.store.getState().patch({
      saving: null,
      remainingSecrets,
      notice: { section: "disconnect", text: "Disconnected from Daytona." },
    });
  };

  /** True when saved, so the row can drop the key it held. */
  saveModelKey = (
    provider: ModelKeyProvider,
    apiKey: string,
  ): Promise<boolean> =>
    this.changeRow(
      "modelKey",
      provider,
      () => this.api.saveModelKey(provider, apiKey),
      "Key saved.",
      "Could not save the key.",
    );

  removeModelKey = (provider: ModelKeyProvider): Promise<boolean> =>
    this.changeRow(
      "modelKey",
      provider,
      () => this.api.deleteModelKey(provider),
      "Key removed.",
      "Could not remove the key.",
    );

  /** Sends the fingerprint that was shown; a key that moved on is refused. */
  confirmHostKey = (key: SshHostKeyConfirmation): Promise<boolean> =>
    this.changeRow(
      "hostKey",
      `${key.host}:${key.port}`,
      () => this.api.confirmSshHostKey(key),
      "Host key confirmed.",
      "Could not confirm the host key.",
      true,
    );

  /**
   * Answers of these calls may be empty or carry the connection, so the
   * connection is always read again. After a refused confirmation it is read
   * again too, because the key it named may have changed meanwhile.
   */
  private async changeRow(
    section: "modelKey" | "hostKey",
    row: string,
    run: () => Promise<void>,
    done: string,
    fallback: string,
    reloadOnFailure = false,
  ): Promise<boolean> {
    if (!this.begin(section, row)) return false;
    const generation = this.generation;
    try {
      await run();
    } catch (cause) {
      if (generation !== this.generation) return false;
      this.store.getState().patch({
        saving: null,
        rowErrors: {
          ...this.store.getState().rowErrors,
          [row]: messageOf(cause, fallback),
        },
      });
      if (reloadOnFailure) await this.reloadConnection(generation);
      return false;
    }
    await this.reloadConnection(generation);
    if (generation !== this.generation) return true;
    this.store
      .getState()
      .patch({ saving: null, notice: { section, text: done } });
    return true;
  }

  /** A failed read keeps the data on screen and offers the page's Retry. */
  private async reloadConnection(generation: number): Promise<void> {
    try {
      const connection = await this.api.connection();
      if (generation !== this.generation) return;
      this.store.getState().patch({ connection });
    } catch (cause) {
      if (generation !== this.generation) return;
      this.store.getState().patch({
        error: messageOf(cause, "Could not load the connection."),
      });
    }
  }

  test = async (): Promise<void> => {
    if (!this.begin("test")) return;
    const generation = this.generation;
    try {
      const test = await this.api.testConnection();
      if (generation !== this.generation) return;
      this.store.getState().patch({ test, saving: null });
    } catch (cause) {
      if (generation === this.generation)
        this.fail("test", cause, "Could not test the connection.");
    }
  };

  /** Limits are replaced whole, so every save carries the saved on/off state. */
  saveLimits = async (limits: DaytonaLimits): Promise<void> => {
    if (!this.begin("limits")) return;
    await this.putLimits("limits", limits, "Limits saved.");
  };

  /** Flips only the switch: the last saved limits go back as they were. */
  setEnabled = async (enabled: boolean): Promise<void> => {
    const saved = this.store.getState().limits;
    if (!saved || !this.begin("enable")) return;
    await this.putLimits(
      "enable",
      { ...saved, enabled },
      enabled ? "Daytona is on." : "Daytona is off.",
    );
  };

  private async putLimits(
    section: ConnectionSection,
    limits: DaytonaLimits,
    text: string,
  ): Promise<void> {
    const generation = this.generation;
    try {
      const saved = await this.api.saveLimits(limits);
      if (generation !== this.generation) return;
      this.store
        .getState()
        .patch({ limits: saved, saving: null, notice: { section, text } });
      this.onChanged();
    } catch (cause) {
      if (generation === this.generation)
        this.fail(section, cause, "Could not save.");
    }
  }
}
