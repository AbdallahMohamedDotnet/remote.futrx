import type {
  DaytonaImage,
  DaytonaLimits,
  DaytonaSection,
  ModelKeyProvider,
  Sandbox,
  SshHostKeyStatus,
} from "@/modules/daytona/models/daytona.ts";

export interface ProjectReference {
  id: string;
  name: string;
}

export interface ChatReference {
  id: string;
  title: string;
}

/** A sandbox's project or chat as the viewer can follow it. */
export interface SandboxLink {
  label: string;
  /** Absent when the viewer cannot open the target. */
  href?: string;
}

export interface SandboxRelations {
  project(sandbox: Sandbox): SandboxLink | null;
  chat(sandbox: Sandbox): SandboxLink | null;
  /** Project names to search, since rows only carry ids. */
  projectName(sandbox: Sandbox): string;
}

export interface SandboxFilters {
  search: string;
  state: string;
}

export interface SectionTab {
  id: DaytonaSection;
  label: string;
  href: string;
}

/** What the frame shows around a section. */
export interface FrameView {
  tabs: SectionTab[];
  /**
   * allowed: show the section. denied: the viewer lacks the right.
   * connect: nothing is connected and the viewer can connect it.
   * unavailable: nothing is connected and the viewer cannot.
   */
  access: "allowed" | "denied" | "connect" | "unavailable";
  denied: string;
  offNotice: boolean;
  canTurnOn: boolean;
  unreachable: string | null;
}

export interface AvailabilityDecision {
  showEntry: boolean;
  /** The tab is open but the viewer should not be on it. */
  redirect: boolean;
}

export interface CreateFormValues {
  name: string;
  image: string;
  cpu: string;
  memoryGiB: string;
  diskGiB: string;
  idleMinutes: string;
  projectId: string;
}

export type CreateField = keyof CreateFormValues;

export interface ImageChoices {
  options: { value: string; label: string; disabled?: boolean }[];
  /** True when the administrator restricted the images. */
  required: boolean;
  /** Set when nothing can be chosen, with the reason. */
  unavailable: string | null;
}

export interface CreateContext {
  limits: DaytonaLimits;
  images: DaytonaImage[];
}

export type CreateOutcome =
  | { kind: "definite"; message: string }
  /** The message is the server's own words, absent when nothing answered. */
  | { kind: "unconfirmed"; message?: string };

export interface LimitsDraft {
  maxSandboxesPerUser: string;
  maxSandboxes: string;
  maxCpu: string;
  maxMemoryGiB: string;
  maxDiskGiB: string;
  idleMinutes: string;
  allowedImages: string;
  blockAll: boolean;
  allowDomains: string;
  allowCidrs: string;
  sendProjectSecrets: boolean;
}

export type LimitsField = keyof LimitsDraft;

export interface ConnectionDraft {
  apiUrl: string;
  apiKey: string;
}

export interface UsageFact {
  label: string;
  value: string;
}

export interface UsageView {
  sandboxes: { value: number; max: number; text: string };
  spend: { value: number; max: number; text: string } | null;
  facts: UsageFact[];
  warnings: string[];
}

export type CreateSubmitResult =
  { kind: "created"; sandbox: Sandbox } | { kind: "busy" } | CreateOutcome;

export type DeleteResult =
  | { kind: "deleted" }
  | { kind: "unconfirmed" }
  | { kind: "failed"; message: string };

export interface ImageRow {
  id: string;
  name: string;
  status: string;
  /** True when Daytona provides the image. */
  platform?: boolean;
  isDefault: boolean;
  /** Null when it is not known. */
  allowed: boolean | null;
}

export interface ModelKeyRow {
  provider: ModelKeyProvider;
  label: string;
  /** The agent that runs on this key. */
  agent: string;
  keySet: boolean;
  summary: string;
  updatedAt?: number;
}

export interface HostKeyEntry {
  /** Stable across reloads: the host and port. */
  id: string;
  host: string;
  port: number;
  address: string;
  fingerprint: string;
  previousFingerprint?: string;
  status: SshHostKeyStatus;
  statusLabel: string;
}
