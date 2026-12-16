import { idempotencyKeyService } from "@/modules/daytona/services/idempotencyKeyService.ts";
import { daytonaApi } from "@/modules/daytona/transport/http/daytonaApi.ts";
import { SandboxCreateSubmission } from "@/modules/daytona/state/memory/sandboxCreateSubmission.ts";

/** One create dialog's submissions, with real keys and the real server. */
export function createSandboxCreateSubmission() {
  return new SandboxCreateSubmission(daytonaApi, () =>
    idempotencyKeyService.create(),
  );
}
