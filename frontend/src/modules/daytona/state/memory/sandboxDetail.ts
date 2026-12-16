import { daytonaApi } from "@/modules/daytona/transport/http/daytonaApi.ts";
import { SandboxDetailController } from "@/modules/daytona/state/memory/sandboxDetailController.ts";
import { createSandboxDetailStore } from "@/modules/daytona/state/memory/sandboxDetailStore.ts";

/** One sandbox page's state and commands, for one mount. */
export function createSandboxDetail() {
  const store = createSandboxDetailStore();
  return { store, commands: new SandboxDetailController(daytonaApi, store) };
}
