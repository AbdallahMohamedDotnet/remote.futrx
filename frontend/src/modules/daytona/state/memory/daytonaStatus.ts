import { daytonaApi } from "@/modules/daytona/transport/http/daytonaApi.ts";
import { DaytonaStatusService } from "@/modules/daytona/state/memory/daytonaStatusService.ts";
import { createDaytonaStatusStore } from "@/modules/daytona/state/memory/daytonaStatusStore.ts";

const store = createDaytonaStatusStore();

/** One status for the whole page: the settings frame and every screen read it. */
export const daytonaStatus = {
  store,
  commands: new DaytonaStatusService(daytonaApi, store),
};
