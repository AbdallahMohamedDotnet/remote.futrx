import { daytonaApi } from "@/modules/daytona/transport/http/daytonaApi.ts";
import { DaytonaChatOptionsController } from "@/modules/daytona/state/memory/daytonaChatOptionsController.ts";
import { createDaytonaChatOptionsStore } from "@/modules/daytona/state/memory/daytonaChatOptionsStore.ts";

/** One project's Daytona chat options, for as long as its empty chat shows. */
export function createDaytonaChatOptions(projectId: string) {
  const store = createDaytonaChatOptionsStore();
  return {
    store,
    commands: new DaytonaChatOptionsController(daytonaApi, store, projectId),
  };
}
