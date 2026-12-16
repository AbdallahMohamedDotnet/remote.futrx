import { ALL_STATES_FILTER } from "@/modules/daytona/constants/daytona.ts";
import type { Sandbox } from "@/modules/daytona/models/daytona.ts";
import type { SandboxFilters } from "@/modules/daytona/models/daytonaViews.ts";
import { sandboxStateService } from "@/modules/daytona/services/sandboxStateService.ts";

class SandboxListService {
  isFiltering(filters: SandboxFilters): boolean {
    return filters.search.trim() !== "" || filters.state !== ALL_STATES_FILTER;
  }

  /** Search is over loaded rows only: the contract has no query parameters. */
  visible(
    sandboxes: Sandbox[],
    filters: SandboxFilters,
    projectName: (sandbox: Sandbox) => string,
  ): Sandbox[] {
    const needle = filters.search.trim().toLowerCase();
    return sandboxes.filter((sandbox) => {
      if (
        filters.state !== ALL_STATES_FILTER &&
        sandboxStateService.filterId(sandbox.state) !== filters.state
      )
        return false;
      if (!needle) return true;
      return [
        sandbox.name,
        sandbox.ownerEmail ?? "",
        sandbox.image,
        projectName(sandbox),
        sandbox.id,
      ].some((field) => field.toLowerCase().includes(needle));
    });
  }

  /** A later page can repeat a row that moved; keep one row per id. */
  append(current: Sandbox[], page: Sandbox[]): Sandbox[] {
    const seen = new Set(current.map((sandbox) => sandbox.id));
    const fresh = new Map(page.map((sandbox) => [sandbox.id, sandbox]));
    return [
      ...current.map((sandbox) => fresh.get(sandbox.id) ?? sandbox),
      ...page.filter((sandbox) => {
        if (seen.has(sandbox.id)) return false;
        seen.add(sandbox.id);
        return true;
      }),
    ];
  }

  /** A new sandbox goes first, replacing any copy a refresh already loaded. */
  prepend(current: Sandbox[], sandbox: Sandbox): Sandbox[] {
    return [sandbox, ...current.filter((item) => item.id !== sandbox.id)];
  }

  replace(current: Sandbox[], sandbox: Sandbox): Sandbox[] {
    return current.map((item) => (item.id === sandbox.id ? sandbox : item));
  }

  remove(current: Sandbox[], id: string): Sandbox[] {
    return current.filter((item) => item.id !== id);
  }

  transitionalIds(sandboxes: Sandbox[]): string[] {
    return sandboxes
      .filter((sandbox) => sandboxStateService.isTransitional(sandbox.state))
      .map((sandbox) => sandbox.id);
  }
}

export const sandboxListService = new SandboxListService();
