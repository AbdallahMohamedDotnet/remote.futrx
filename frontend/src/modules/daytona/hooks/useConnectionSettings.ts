import { h } from "preact";
import { useEffect, useMemo, useState } from "preact/hooks";
import { useStore } from "zustand";
import { useConfirm } from "@/core/hooks/useConfirm.ts";
import { connectionFormService } from "@/modules/daytona/services/connectionFormService.ts";
import type { ConnectionPlan } from "@/modules/daytona/services/connectionFormService.ts";
import { modelKeyService } from "@/modules/daytona/services/modelKeyService.ts";
import { sshHostKeyService } from "@/modules/daytona/services/sshHostKeyService.ts";
import { limitsFormService } from "@/modules/daytona/services/limitsFormService.ts";
import type { LimitsValidation } from "@/modules/daytona/services/limitsFormService.ts";
import { createDaytonaConnection } from "@/modules/daytona/state/memory/daytonaConnection.ts";
import type {
  ConnectionDraft,
  HostKeyEntry,
  LimitsDraft,
  ModelKeyRow,
} from "@/modules/daytona/models/daytonaViews.ts";
import type {
  DaytonaConnection,
  DaytonaConnectionTest,
  DaytonaLimits,
  ModelKeyProvider,
} from "@/modules/daytona/models/daytona.ts";
import type {
  ConnectionNotice,
  ConnectionSection,
} from "@/modules/daytona/models/daytonaState.ts";

export interface ConnectionSettings {
  connection: DaytonaConnection | null;
  limits: DaytonaLimits | null;
  loading: boolean;
  error: string | null;
  saving: ConnectionSection | null;
  errors: Partial<Record<ConnectionSection, string>>;
  notice: ConnectionNotice | null;
  /** Daytona secrets the last disconnect could not delete. */
  remainingSecrets: string[];
  test: DaytonaConnectionTest | null;
  reload: () => Promise<void>;
  connectionDraft: ConnectionDraft;
  setConnectionDraft: (draft: ConnectionDraft) => void;
  plan: ConnectionPlan | null;
  connectionDirty: boolean;
  keyHint: string;
  saveConnection: () => Promise<void>;
  testConnection: () => Promise<void>;
  disconnect: () => Promise<void>;
  limitsDraft: LimitsDraft | null;
  setLimitsDraft: (draft: LimitsDraft) => void;
  validation: LimitsValidation | null;
  limitsDirty: boolean;
  clearsLists: boolean;
  /** Image names that could be added to the allowed list, empty if unknown. */
  suggestions: string[];
  saveLimits: () => Promise<void>;
  setEnabled: (enabled: boolean) => Promise<void>;
  modelKeyRows: ModelKeyRow[];
  hostKeyEntries: HostKeyEntry[];
  /** Server errors by row: a provider, or a host and port. */
  rowErrors: Record<string, string>;
  /** The model key or host key row a request is working on. */
  busyRow: string | null;
  /** True when saved; a blank key is refused without a request. */
  saveModelKey: (provider: ModelKeyProvider, typed: string) => Promise<boolean>;
  removeModelKey: (row: ModelKeyRow) => Promise<void>;
  confirmHostKey: (entry: HostKeyEntry) => Promise<void>;
}

const EMPTY_CONNECTION: ConnectionDraft = { apiUrl: "", apiKey: "" };

/** The connection page: two independent drafts over the saved server state. */
export function useConnectionSettings(): ConnectionSettings {
  const [{ store, commands }] = useState(createDaytonaConnection);
  const confirm = useConfirm();
  const connection = useStore(store, (state) => state.connection);
  const limits = useStore(store, (state) => state.limits);
  const imageNames = useStore(store, (state) => state.imageNames);
  const loading = useStore(store, (state) => state.loading);
  const error = useStore(store, (state) => state.error);
  const saving = useStore(store, (state) => state.saving);
  const errors = useStore(store, (state) => state.errors);
  const notice = useStore(store, (state) => state.notice);
  const test = useStore(store, (state) => state.test);
  const remainingSecrets = useStore(store, (state) => state.remainingSecrets);
  const activeRow = useStore(store, (state) => state.activeRow);
  const rowErrors = useStore(store, (state) => state.rowErrors);
  const [connectionDraft, setConnectionDraft] =
    useState<ConnectionDraft>(EMPTY_CONNECTION);
  const [limitsDraft, setLimitsDraft] = useState<LimitsDraft | null>(null);

  useEffect(() => {
    void commands.load();
    return commands.dispose;
  }, [commands]);

  // A saved connection replaces the form, and with it any typed key. Reading
  // the model keys or host keys again must not, so only what the form shows
  // is compared.
  const savedConnectionKey = connection
    ? JSON.stringify([
        connection.apiUrl,
        connection.keySet,
        connection.keyHint,
        connection.projectId,
      ])
    : "";
  useEffect(() => {
    if (connection)
      setConnectionDraft(connectionFormService.toDraft(connection));
  }, [savedConnectionKey]);

  // Turning Daytona on or off must not discard what is typed in the limits
  // form, so the draft follows the saved limits only, not their switch.
  const savedLimitsKey = limits
    ? JSON.stringify(limitsFormService.toDraft(limits))
    : "";
  useEffect(() => {
    setLimitsDraft(limits ? limitsFormService.toDraft(limits) : null);
  }, [savedLimitsKey]);

  const plan = connection
    ? connectionFormService.plan(connection, connectionDraft)
    : null;
  const validation = limitsDraft
    ? limitsFormService.validate(limitsDraft)
    : null;
  const suggestions = useMemo(
    () =>
      limitsDraft && imageNames
        ? limitsFormService.unlistedImages(limitsDraft, imageNames)
        : [],
    [limitsDraft, imageNames],
  );

  return {
    connection,
    limits,
    loading,
    error,
    saving,
    errors,
    notice,
    remainingSecrets,
    test,
    reload: commands.load,
    connectionDraft,
    setConnectionDraft,
    plan,
    connectionDirty: connection
      ? connectionFormService.isDirty(connection, connectionDraft)
      : false,
    keyHint: connection ? connectionFormService.keyHint(connection) : "",
    saveConnection: async () => {
      if (!plan?.input) return;
      if (!(await commands.saveConnection(plan.input))) return;
      // Whatever the saved connection looks like, the typed key is gone.
      const saved = store.getState().connection;
      setConnectionDraft((draft) =>
        saved ? connectionFormService.toDraft(saved) : { ...draft, apiKey: "" },
      );
    },
    testConnection: commands.test,
    disconnect: async () => {
      const agreed = await confirm({
        title: "Disconnect from Daytona",
        message:
          "Sandboxes keep existing in Daytona and may keep costing money. Remote can no longer show or stop them. Remote also tries to delete the secrets of the model keys in Daytona. Chats in Daytona stop working until Daytona is connected again.",
        confirmLabel: "Disconnect",
        tone: "danger",
      });
      if (agreed) await commands.disconnect();
    },
    limitsDraft,
    setLimitsDraft,
    validation,
    limitsDirty:
      limits && limitsDraft
        ? limitsFormService.isDirty(limitsDraft, limits)
        : false,
    clearsLists: limitsDraft
      ? limitsFormService.willClearAllowLists(limitsDraft)
      : false,
    suggestions,
    saveLimits: async () => {
      if (!limits || !limitsDraft) return;
      const next = limitsFormService.toLimits(limitsDraft, limits);
      if (next) await commands.saveLimits(next);
    },
    setEnabled: commands.setEnabled,
    modelKeyRows: connection ? modelKeyService.rows(connection.modelKeys) : [],
    hostKeyEntries: connection
      ? sshHostKeyService.entries(connection.sshHostKeys)
      : [],
    rowErrors,
    busyRow: saving === "modelKey" || saving === "hostKey" ? activeRow : null,
    saveModelKey: async (provider, typed) => {
      const apiKey = modelKeyService.prepare(typed);
      return apiKey ? commands.saveModelKey(provider, apiKey) : false;
    },
    removeModelKey: async (row) => {
      const { title, message } = modelKeyService.removal(row.provider);
      const agreed = await confirm({
        title,
        message,
        confirmLabel: "Remove key",
        tone: "danger",
      });
      if (agreed) await commands.removeModelKey(row.provider);
    },
    confirmHostKey: async (entry) => {
      const { title, lead, confirmLabel, tone } =
        sshHostKeyService.dialog(entry);
      const agreed = await confirm({
        title,
        message: h(
          "div",
          { class: "space-y-2" },
          h("p", null, lead),
          h(
            "p",
            { class: "break-all" },
            "Host ",
            h("span", { class: "font-mono" }, entry.address),
          ),
          h(
            "p",
            { class: "break-all" },
            "Fingerprint ",
            h("span", { class: "font-mono" }, entry.fingerprint),
          ),
        ),
        confirmLabel,
        tone,
      });
      if (agreed)
        await commands.confirmHostKey(sshHostKeyService.confirmation(entry));
    },
  };
}
