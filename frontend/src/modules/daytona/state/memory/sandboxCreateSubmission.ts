import type { CreateSandboxRequest } from "@/modules/daytona/models/daytona.ts";
import type { SandboxCreateApi } from "@/modules/daytona/models/daytonaPorts.ts";
import type { CreateSubmitResult } from "@/modules/daytona/models/daytonaViews.ts";
import { createSandboxService } from "@/modules/daytona/services/createSandboxService.ts";

/**
 * One create dialog's submissions. The same request is sent under the same
 * key until it succeeds, so a retry after a lost answer cannot create a second
 * sandbox; a changed request gets a new key.
 */
export class SandboxCreateSubmission {
  private readonly api: SandboxCreateApi;
  private readonly newKey: () => string;
  private key = "";
  private body = "";
  private inFlight = false;

  constructor(api: SandboxCreateApi, newKey: () => string) {
    this.api = api;
    this.newKey = newKey;
  }

  /** The flag is set before any await, so a second Enter or click finds it. */
  submit = async (
    request: CreateSandboxRequest,
    projectName?: string,
  ): Promise<CreateSubmitResult> => {
    if (this.inFlight) return { kind: "busy" };
    this.inFlight = true;
    const body = JSON.stringify(request);
    if (!this.key || body !== this.body) {
      this.key = this.newKey();
      this.body = body;
    }
    try {
      const sandbox = await this.api.create(request, this.key);
      this.key = "";
      this.body = "";
      return { kind: "created", sandbox };
    } catch (cause) {
      return createSandboxService.outcome(cause, projectName);
    } finally {
      this.inFlight = false;
    }
  };
}
