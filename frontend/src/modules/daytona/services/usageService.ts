import type { DaytonaUsage } from "@/modules/daytona/models/daytona.ts";
import type {
  UsageFact,
  UsageView,
} from "@/modules/daytona/models/daytonaViews.ts";
import { sandboxFormatService } from "@/modules/daytona/services/sandboxFormatService.ts";

class UsageService {
  /** Absent fields are left out: a missing value is not zero and not 1970. */
  view(usage: DaytonaUsage, now = Date.now()): UsageView {
    const format = sandboxFormatService;
    const facts: UsageFact[] = [];
    const warnings: string[] = [];
    if (usage.periodStart)
      facts.push({
        label: "Billing period started",
        value: format.date(usage.periodStart),
      });
    if (usage.evaluatedAt)
      facts.push({
        label: "Daytona last evaluated",
        value: format.dateTime(usage.evaluatedAt),
      });
    if (usage.exceededAt)
      warnings.push(
        `The spending limit was exceeded on ${format.dateTime(usage.exceededAt)}.`,
      );
    if (usage.stopAt)
      warnings.push(
        `${usage.stopAt > now ? "Daytona will stop sandboxes on" : "Daytona stopped sandboxes on"} ${format.dateTime(usage.stopAt)}.`,
      );
    let spend: UsageView["spend"] = null;
    if (usage.spentCents !== undefined) {
      const spent = format.money(usage.spentCents);
      if (usage.monthlyLimitCents !== undefined && usage.monthlyLimitCents > 0)
        spend = {
          value: usage.spentCents,
          max: usage.monthlyLimitCents,
          text: `${spent} of ${format.money(usage.monthlyLimitCents)}`,
        };
      else facts.unshift({ label: "Spent this period", value: spent });
    } else if (usage.monthlyLimitCents !== undefined)
      facts.unshift({
        label: "Monthly limit",
        value: format.money(usage.monthlyLimitCents),
      });
    return {
      sandboxes: {
        value: usage.sandboxes,
        max: usage.maxSandboxes,
        text:
          usage.maxSandboxes > 0
            ? `${usage.sandboxes} of ${usage.maxSandboxes}`
            : String(usage.sandboxes),
      },
      spend,
      facts,
      warnings,
    };
  }
}

export const usageService = new UsageService();
