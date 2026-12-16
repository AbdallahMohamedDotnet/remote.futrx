import { daytonaApi } from "@/modules/daytona/transport/http/daytonaApi.ts";
import { SandboxListController } from "@/modules/daytona/state/memory/sandboxListController.ts";
import { createSandboxListStore } from "@/modules/daytona/state/memory/sandboxListStore.ts";

/** The sandbox list, its paging and its live updates, for one mount. */
export function createSandboxList() {
  const store = createSandboxListStore();
  return { store, commands: new SandboxListController(daytonaApi, store) };
}
