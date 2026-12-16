/** Sandbox lifecycle actions the server may offer; others are ignored. */
export type SandboxAction = "start" | "resume" | "pause" | "stop" | "delete";

/** Unix milliseconds throughout, as the server sends them. */
export interface Sandbox {
  id: string;
  name: string;
  /** Usually one of SANDBOX_STATES, but a newer server may send others. */
  state: string;
  image: string;
  cpu: number;
  memoryGiB: number;
  diskGiB: number;
  region: string;
  ownerEmail?: string;
  projectId?: string;
  chatId?: string;
  createdAt: number;
  updatedAt: number;
  lastError?: string;
  /** Already filtered by permission and state: the only buttons to offer. */
  actions: string[];
  owned: boolean;
  /** False for sandboxes this Remote server did not create. */
  managed: boolean;
}

export interface SandboxPage {
  sandboxes: Sandbox[];
  nextCursor?: string;
}

export type SandboxScope = "mine" | "all";

export interface DaytonaCan {
  manageConnection: boolean;
  viewAll: boolean;
  manageAll: boolean;
  create: boolean;
  manageImages: boolean;
  viewUsage: boolean;
}

export interface DaytonaStatus {
  configured: boolean;
  enabled: boolean;
  reachable: boolean;
  reason?: string;
  can: DaytonaCan;
}

export interface DaytonaConnection {
  apiUrl: string;
  projectId?: string;
  keySet: boolean;
  /** Last four characters of the saved key. */
  keyHint?: string;
  instanceId: string;
  checkedAt?: number;
}

/** Only what changed: the key is write-only and never read back. */
export interface DaytonaConnectionInput {
  apiUrl?: string;
  apiKey?: string;
}

export interface DaytonaConnectionTest {
  ok: boolean;
  reason?: string;
  projectId?: string;
  projectName?: string;
  missingPermissions: string[];
  checkedAt: number;
}

export interface DaytonaNetworkPolicy {
  blockAll: boolean;
  allowDomains: string[];
  allowCidrs: string[];
}

export interface DaytonaLimits {
  enabled: boolean;
  maxSandboxesPerUser: number;
  maxSandboxes: number;
  maxCpu: number;
  maxMemoryGiB: number;
  maxDiskGiB: number;
  idleMinutes: number;
  allowedImages: string[];
  network: DaytonaNetworkPolicy;
}

export interface DaytonaImage {
  id: string;
  name: string;
  status: string;
  /** True when Daytona provides the image. */
  platform?: boolean;
  default?: boolean;
}

export interface DaytonaUsage {
  monthlyLimitCents?: number;
  spentCents?: number;
  periodStart?: number;
  evaluatedAt?: number;
  exceededAt?: number;
  stopAt?: number;
  sandboxes: number;
  maxSandboxes: number;
}

export interface CreateSandboxRequest {
  name: string;
  image?: string;
  cpu: number;
  memoryGiB: number;
  diskGiB: number;
  idleMinutes?: number;
  projectId?: string;
}

/** What the sandbox list needs to know about the section a user is in. */
export type DaytonaSection = "sandboxes" | "images" | "usage" | "connection";
