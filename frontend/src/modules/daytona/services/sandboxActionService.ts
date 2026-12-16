import {
  ACTIONS_NEEDING_ENABLED,
  ACTION_LABELS,
  ACTION_ORDER,
  ACTION_PENDING_LABELS,
} from "@/modules/daytona/constants/daytona.ts";
import type {
  Sandbox,
  SandboxAction,
} from "@/modules/daytona/models/daytona.ts";

class SandboxActionService {
  /**
   * The buttons to offer: exactly what the server listed, in a fixed order,
   * without names this client does not know. A turned-off connection cannot
   * start or resume, whatever the list says.
   */
  available(sandbox: Sandbox, enabled: boolean): SandboxAction[] {
    return ACTION_ORDER.filter(
      (action) =>
        sandbox.actions.includes(action) &&
        (enabled || !ACTIONS_NEEDING_ENABLED.includes(action)),
    );
  }

  label(action: SandboxAction): string {
    return ACTION_LABELS[action];
  }

  pendingLabel(action: SandboxAction): string {
    return ACTION_PENDING_LABELS[action];
  }
}

export const sandboxActionService = new SandboxActionService();
