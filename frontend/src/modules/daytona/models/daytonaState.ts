import type {
  DaytonaChatOptions,
  DaytonaConnection,
  DaytonaConnectionTest,
  DaytonaLimits,
  DaytonaStatus,
  Sandbox,
  SandboxAction,
  SandboxScope,
} from "@/modules/daytona/models/daytona.ts";

export interface Patch<State> {
  patch(partial: Partial<State>): void;
}

/** A store as the controllers use it: read the state, patch it. */
export interface StateStore<State> {
  getState(): State & Patch<State>;
}

export interface DaytonaStatusState {
  status: DaytonaStatus | null;
  loading: boolean;
  error: string | null;
}

export interface SandboxListState {
  scope: SandboxScope;
  sandboxes: Sandbox[];
  /** Empty once the last page is loaded. */
  cursor: string;
  /** True after a first page has arrived for the current scope. */
  loaded: boolean;
  loading: boolean;
  loadingMore: boolean;
  error: string | null;
  /** Live updates gave up after repeated failures. */
  pollStopped: boolean;
}

export interface SandboxDetailState {
  sandbox: Sandbox | null;
  loading: boolean;
  error: string | null;
  notFound: boolean;
  /** The action in flight, if any. */
  pending: SandboxAction | null;
  actionError: string | null;
  pollStopped: boolean;
}

export type ConnectionSection =
  | "connection"
  | "limits"
  | "test"
  | "enable"
  | "disconnect"
  | "modelKey"
  | "hostKey";

export interface ConnectionNotice {
  section: ConnectionSection;
  text: string;
}

export interface DaytonaConnectionState {
  connection: DaytonaConnection | null;
  limits: DaytonaLimits | null;
  /** Image names the project offers; null when they could not be read. */
  imageNames: string[] | null;
  loading: boolean;
  error: string | null;
  saving: ConnectionSection | null;
  /** Server errors per form, shown beside it. */
  errors: Partial<Record<ConnectionSection, string>>;
  /** The last successful action, shown in the card that produced it. */
  notice: ConnectionNotice | null;
  test: DaytonaConnectionTest | null;
  /** The model key or host key row a save, remove or confirm is working on. */
  activeRow: string | null;
  /** Daytona secrets a disconnect could not delete, until the next action. */
  remainingSecrets: string[];
  /** Server errors per row of those two cards. */
  rowErrors: Record<string, string>;
}

export interface DaytonaChatOptionsState {
  options: DaytonaChatOptions | null;
  loading: boolean;
  /** Set when the last read failed; the options of an earlier read stay. */
  error: string | null;
}
