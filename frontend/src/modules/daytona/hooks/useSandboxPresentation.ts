import { daytonaPathService } from "@/core/services/daytonaPathService.ts";
import { sandboxActionService } from "@/modules/daytona/services/sandboxActionService.ts";
import { sandboxFormatService } from "@/modules/daytona/services/sandboxFormatService.ts";
import { sandboxStateService } from "@/modules/daytona/services/sandboxStateService.ts";
import { sandboxListService } from "@/modules/daytona/services/sandboxListService.ts";
import { limitsFormService } from "@/modules/daytona/services/limitsFormService.ts";
import { usageService } from "@/modules/daytona/services/usageService.ts";

/** Formatting and wording the screens share, read-only and stateless. */
export function useSandboxPresentation() {
  return {
    format: sandboxFormatService,
    states: sandboxStateService,
    actions: sandboxActionService,
    paths: daytonaPathService,
    list: sandboxListService,
    limits: limitsFormService,
    usage: usageService,
  };
}
