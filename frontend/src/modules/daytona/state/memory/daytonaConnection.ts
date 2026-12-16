import { daytonaApi } from "@/modules/daytona/transport/http/daytonaApi.ts";
import { DaytonaConnectionController } from "@/modules/daytona/state/memory/daytonaConnectionController.ts";
import { createDaytonaConnectionStore } from "@/modules/daytona/state/memory/daytonaConnectionStore.ts";
import { daytonaStatus } from "@/modules/daytona/state/memory/daytonaStatus.ts";

/** The connection page's saved connection and limits, for one mount. */
export function createDaytonaConnection() {
  const store = createDaytonaConnectionStore();
  return {
    store,
    commands: new DaytonaConnectionController(daytonaApi, store, () => {
      void daytonaStatus.commands.reload();
    }),
  };
}
