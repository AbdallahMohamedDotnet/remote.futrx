import type {
  CreateSandboxRequest,
  DaytonaConnection,
  DaytonaConnectionInput,
  DaytonaChatOptions,
  DaytonaConnectionTest,
  DaytonaImage,
  DaytonaLimits,
  DaytonaStatus,
  ModelKeyProvider,
  Sandbox,
  SandboxAction,
  SandboxPage,
  SandboxScope,
  SshHostKeyConfirmation,
} from "@/modules/daytona/models/daytona.ts";

/** Server operations, grouped by who needs them so a test can fake only those. */
export interface DaytonaStatusApi {
  status(): Promise<DaytonaStatus>;
}

export interface SandboxListApi {
  list(
    scope: SandboxScope,
    options: { limit: number; cursor?: string },
  ): Promise<SandboxPage>;
  get(id: string): Promise<Sandbox>;
}

export interface SandboxDetailApi {
  get(id: string): Promise<Sandbox>;
  act(id: string, action: Exclude<SandboxAction, "delete">): Promise<Sandbox>;
  remove(id: string): Promise<void>;
}

export interface SandboxCreateApi {
  create(
    request: CreateSandboxRequest,
    idempotencyKey: string,
  ): Promise<Sandbox>;
}

export interface DaytonaConnectionApi {
  connection(): Promise<DaytonaConnection>;
  saveConnection(input: DaytonaConnectionInput): Promise<DaytonaConnection>;
  /** The names of the Daytona secrets that could not be deleted. */
  deleteConnection(): Promise<string[]>;
  testConnection(): Promise<DaytonaConnectionTest>;
  limits(): Promise<DaytonaLimits>;
  saveLimits(limits: DaytonaLimits): Promise<DaytonaLimits>;
  images(): Promise<{ images: DaytonaImage[] }>;
  saveModelKey(provider: ModelKeyProvider, apiKey: string): Promise<void>;
  deleteModelKey(provider: ModelKeyProvider): Promise<void>;
  confirmSshHostKey(key: SshHostKeyConfirmation): Promise<void>;
}

export interface DaytonaChatOptionsApi {
  chatOptions(projectId: string): Promise<DaytonaChatOptions>;
}
