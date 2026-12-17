import type {
  DaytonaSection,
  SandboxAction,
} from "@/modules/daytona/models/daytona.ts";

export const SANDBOX_PAGE_SIZE = 25;
export const SANDBOX_POLL_INTERVAL_MS = 3000;
export const SANDBOX_POLL_CONCURRENCY = 6;
export const SANDBOX_POLL_FAILURE_LIMIT = 5;

export const TRANSITIONAL_STATES: readonly string[] = [
  "queued",
  "creating",
  "starting",
  "pausing",
  "stopping",
  "destroying",
];

export const STATE_LABELS: Record<string, string> = {
  started: "Running",
  queued: "Queued",
  creating: "Creating",
  starting: "Starting",
  pausing: "Pausing",
  paused: "Paused",
  stopping: "Stopping",
  stopped: "Stopped",
  destroying: "Deleting",
  destroyed: "Deleted",
  error: "Error",
  unknown: "Unknown",
};

export type StateTone = "good" | "busy" | "idle" | "bad";

export const STATE_TONES: Record<string, StateTone> = {
  started: "good",
  queued: "busy",
  creating: "busy",
  starting: "busy",
  pausing: "busy",
  stopping: "busy",
  destroying: "busy",
  paused: "idle",
  stopped: "idle",
  destroyed: "idle",
  error: "bad",
  unknown: "idle",
};

export const STATE_TONE_CLASSES: Record<StateTone, string> = {
  good: "bg-accent-green",
  busy: "bg-accent-blue",
  idle: "bg-ink-400",
  bad: "bg-accent-red",
};

/** The filter choices: each groups the contract states that read alike. */
export const STATE_FILTER_GROUPS: readonly {
  id: string;
  label: string;
  states: readonly string[];
}[] = [
  { id: "started", label: "Running", states: ["started"] },
  {
    id: "starting",
    label: "Starting",
    states: ["queued", "creating", "starting"],
  },
  { id: "paused", label: "Paused", states: ["pausing", "paused"] },
  { id: "stopped", label: "Stopped", states: ["stopping", "stopped"] },
  { id: "deleting", label: "Deleting", states: ["destroying", "destroyed"] },
  { id: "error", label: "Error", states: ["error"] },
];

export const ALL_STATES_FILTER = "all";
export const UNKNOWN_STATE_FILTER = "unknown";

export const ACTION_ORDER: readonly SandboxAction[] = [
  "start",
  "resume",
  "pause",
  "stop",
  "delete",
];

export const ACTION_LABELS: Record<SandboxAction, string> = {
  start: "Start",
  resume: "Resume",
  pause: "Pause",
  stop: "Stop",
  delete: "Delete",
};

export const ACTION_PENDING_LABELS: Record<SandboxAction, string> = {
  start: "Starting…",
  resume: "Resuming…",
  pause: "Pausing…",
  stop: "Stopping…",
  delete: "Deleting…",
};

/** These actions need the connection switched on; the others never do. */
export const ACTIONS_NEEDING_ENABLED: readonly SandboxAction[] = [
  "start",
  "resume",
];

export const SANDBOX_NAME_MAX = 63;
export const SANDBOX_NAME_PATTERN = /^[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?$/;
export const SANDBOX_NAME_HINT =
  "Letters, digits and dashes. Start and end with a letter or digit. Up to 63 characters.";

export const CREATE_DEFAULTS = { cpu: 1, memoryGiB: 2, diskGiB: 10 } as const;
export const CPU_STEP = 0.5;
export const DEFAULT_IMAGE_VALUE = "";
export const NO_PROJECT_VALUE = "";

export const LOCAL_HOSTS: readonly string[] = ["localhost", "127.0.0.1"];

export const EMPTY_IMAGE_LIST_NOTICE =
  "The list is empty, so every image in the Daytona project is allowed.";

export const RESTRICTED_IMAGE_LIST_NOTICE =
  "Only these images are allowed. An empty list allows every image in the Daytona project.";

/** The create form's fields in the order they appear on screen. */
export const CREATE_FIELD_ORDER = [
  "name",
  "image",
  "cpu",
  "memoryGiB",
  "diskGiB",
  "idleMinutes",
  "projectId",
] as const;

export const SECTIONS: readonly {
  id: DaytonaSection;
  label: string;
  denied: string;
}[] = [
  {
    id: "sandboxes",
    label: "Sandboxes",
    denied: "You do not have permission to view sandboxes.",
  },
  {
    id: "images",
    label: "Images",
    denied: "You do not have permission to manage images.",
  },
  {
    id: "usage",
    label: "Usage",
    denied: "You do not have permission to view Daytona usage.",
  },
  {
    id: "connection",
    label: "Connection",
    denied: "You do not have permission to manage the Daytona connection.",
  },
];

export const DAYTONA_OFF_NOTICE =
  "Daytona is turned off. You can still view, stop, pause and delete sandboxes, but not create, start or resume them.";

/** Touch screens get the larger target; the base height is the minimum. */
export const TOUCH_TARGET = "[@media(pointer:coarse)]:min-h-10";

export const INPUT_CLASS =
  "w-full min-h-9 rounded-control border border-line bg-inset px-3 text-[13px] text-ink-100 placeholder:text-ink-500 focus:outline-none focus:border-accent-blue focus-visible:outline focus-visible:outline-2 focus-visible:outline-accent-blue disabled:opacity-50 aria-[invalid=true]:border-accent-red/60 [@media(pointer:coarse)]:min-h-10";

/** The providers a model key can be saved for, in the order they are shown. */
export const MODEL_KEY_PROVIDERS = [
  { provider: "anthropic", label: "Anthropic", agent: "Claude Code" },
  { provider: "openai", label: "OpenAI", agent: "Codex" },
] as const;
