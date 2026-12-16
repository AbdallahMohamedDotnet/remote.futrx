import { useEffect, useMemo, useState } from "preact/hooks";
import { useStore } from "zustand";
import { useConfirm } from "@/core/hooks/useConfirm.ts";
import { connectionFormService } from "@/modules/daytona/services/connectionFormService.ts";
import type { ConnectionPlan } from "@/modules/daytona/services/connectionFormService.ts";
import { limitsFormService } from "@/modules/daytona/services/limitsFormService.ts";
import type { LimitsValidation } from "@/modules/daytona/services/limitsFormService.ts";
import { createDaytonaConnection } from "@/modules/daytona/state/memory/daytonaConnection.ts";
import type {
  ConnectionDraft,
  LimitsDraft,
} from "@/modules/daytona/models/daytonaViews.ts";
import type {
  DaytonaConnection,
  DaytonaConnectionTest,
  DaytonaLimits,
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
  const [connectionDraft, setConnectionDraft] =
    useState<ConnectionDraft>(EMPTY_CONNECTION);
  const [limitsDraft, setLimitsDraft] = useState<LimitsDraft | null>(null);

  useEffect(() => {
    void commands.load();
    return commands.dispose;
  }, [commands]);

  // A saved connection replaces the form, and with it any typed key.
  useEffect(() => {
    if (connection)
      setConnectionDraft(connectionFormService.toDraft(connection));
  }, [connection]);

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
      if (await commands.saveConnection(plan.input))
        setConnectionDraft((draft) => ({ ...draft, apiKey: "" }));
    },
    testConnection: commands.test,
    disconnect: async () => {
      const agreed = await confirm({
        title: "Disconnect from Daytona",
        message:
          "Sandboxes keep existing in Daytona and may keep costing money. Remote can no longer show or stop them.",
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
  };
}
