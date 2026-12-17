import { API_ROUTES } from "@/core/constants/routes.ts";
import { requestJson } from "@/core/transport/http/apiRequest.ts";
import type {
  CreateSandboxRequest,
  DaytonaConnection,
  DaytonaChatOptions,
  DaytonaConnectionInput,
  DaytonaConnectionTest,
  DaytonaImage,
  DaytonaLimits,
  DaytonaStatus,
  DaytonaUsage,
  ModelKeyProvider,
  Sandbox,
  SandboxAction,
  SandboxPage,
  SandboxScope,
  SshHostKeyConfirmation,
} from "@/modules/daytona/models/daytona.ts";

const routes = API_ROUTES.daytona;

/** The one place a server older than the model keys and host keys is tolerated. */
type ConnectionWire = Omit<DaytonaConnection, "modelKeys" | "sshHostKeys"> &
  Partial<Pick<DaytonaConnection, "modelKeys" | "sshHostKeys">>;
type LimitsWire = Omit<DaytonaLimits, "sendProjectSecrets"> &
  Partial<Pick<DaytonaLimits, "sendProjectSecrets">>;

const toConnection = (wire: ConnectionWire): DaytonaConnection => ({
  ...wire,
  modelKeys: wire.modelKeys ?? [],
  sshHostKeys: wire.sshHostKeys ?? [],
});

type ChatOptionsWire = Partial<
  Omit<DaytonaChatOptions, "repository"> & {
    repository: Partial<DaytonaChatOptions["repository"]>;
  }
>;

const toChatOptions = (wire: ChatOptionsWire): DaytonaChatOptions => ({
  available: wire.available === true,
  reason: wire.reason,
  providers: wire.providers ?? [],
  repository: {
    origin: "",
    branch: "",
    commit: "",
    dirty: false,
    unpushed: false,
    ...wire.repository,
  },
  sendsProjectSecrets: wire.sendsProjectSecrets === true,
});

const toLimits = (wire: LimitsWire): DaytonaLimits => ({
  ...wire,
  sendProjectSecrets: wire.sendProjectSecrets ?? false,
});

/**
 * These answer with the connection or with nothing, and the caller reads the
 * connection again either way, so an empty 200 body is not a failure.
 */
async function acknowledged(
  method: "PUT" | "DELETE" | "POST",
  url: string,
  body?: unknown,
): Promise<void> {
  try {
    await requestJson<unknown>(method, url, body);
  } catch (cause) {
    if (!(cause instanceof SyntaxError)) throw cause;
  }
}

export const daytonaApi = {
  status: () => requestJson<DaytonaStatus>("GET", routes.status),
  list: (scope: SandboxScope, options: { limit: number; cursor?: string }) => {
    const query = new URLSearchParams({
      scope,
      limit: String(options.limit),
    });
    if (options.cursor) query.set("cursor", options.cursor);
    return requestJson<SandboxPage>("GET", routes.sandboxes(query.toString()));
  },
  get: (id: string) => requestJson<Sandbox>("GET", routes.sandbox(id)),
  create: (request: CreateSandboxRequest, idempotencyKey: string) =>
    requestJson<Sandbox>("POST", routes.sandboxes(""), request, {
      headers: { "Idempotency-Key": idempotencyKey },
    }),
  act: (id: string, action: Exclude<SandboxAction, "delete">) =>
    requestJson<Sandbox>("POST", routes.sandboxAction(id, action)),
  remove: (id: string) => requestJson<void>("DELETE", routes.sandbox(id)),
  images: () => requestJson<{ images: DaytonaImage[] }>("GET", routes.images),
  usage: () => requestJson<DaytonaUsage>("GET", routes.usage),
  limits: () => requestJson<LimitsWire>("GET", routes.limits).then(toLimits),
  saveLimits: (limits: DaytonaLimits) =>
    requestJson<LimitsWire>("PUT", routes.limits, limits).then(toLimits),
  connection: () =>
    requestJson<ConnectionWire>("GET", routes.connection).then(toConnection),
  saveConnection: (input: DaytonaConnectionInput) =>
    requestJson<ConnectionWire>("PUT", routes.connection, input).then(
      toConnection,
    ),
  chatOptions: (projectId: string) =>
    requestJson<ChatOptionsWire>("GET", routes.chatOptions(projectId)).then(
      toChatOptions,
    ),
  saveModelKey: (provider: ModelKeyProvider, apiKey: string) =>
    acknowledged("PUT", routes.modelKey(provider), { apiKey }),
  deleteModelKey: (provider: ModelKeyProvider) =>
    acknowledged("DELETE", routes.modelKey(provider)),
  confirmSshHostKey: (key: SshHostKeyConfirmation) =>
    acknowledged("POST", routes.confirmSshHostKey, key),
  deleteConnection: async (): Promise<string[]> => {
    try {
      const answer = await requestJson<{ remainingSecrets?: string[] } | void>(
        "DELETE",
        routes.connection,
      );
      return (answer && answer.remainingSecrets) || [];
    } catch (cause) {
      // An answer without a body still means the connection is gone.
      if (cause instanceof SyntaxError) return [];
      throw cause;
    }
  },
  testConnection: () =>
    requestJson<DaytonaConnectionTest>("POST", routes.connectionTest),
};
