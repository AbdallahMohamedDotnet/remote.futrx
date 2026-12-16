import { API_ROUTES } from "@/core/constants/routes.ts";
import { requestJson } from "@/core/transport/http/apiRequest.ts";
import type {
  CreateSandboxRequest,
  DaytonaConnection,
  DaytonaConnectionInput,
  DaytonaConnectionTest,
  DaytonaImage,
  DaytonaLimits,
  DaytonaStatus,
  DaytonaUsage,
  Sandbox,
  SandboxAction,
  SandboxPage,
  SandboxScope,
} from "@/modules/daytona/models/daytona.ts";

const routes = API_ROUTES.daytona;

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
  limits: () => requestJson<DaytonaLimits>("GET", routes.limits),
  saveLimits: (limits: DaytonaLimits) =>
    requestJson<DaytonaLimits>("PUT", routes.limits, limits),
  connection: () => requestJson<DaytonaConnection>("GET", routes.connection),
  saveConnection: (input: DaytonaConnectionInput) =>
    requestJson<DaytonaConnection>("PUT", routes.connection, input),
  deleteConnection: () => requestJson<void>("DELETE", routes.connection),
  testConnection: () =>
    requestJson<DaytonaConnectionTest>("POST", routes.connectionTest),
};
