import { useMemo } from "preact/hooks";
import { daytonaReadService } from "@/modules/daytona/services/daytonaReadService.ts";
import { imageListService } from "@/modules/daytona/services/imageListService.ts";
import { usageService } from "@/modules/daytona/services/usageService.ts";
import { useLoadedResource } from "@/modules/daytona/hooks/useLoadedResource.ts";
import type {
  ImageRow,
  UsageView,
} from "@/modules/daytona/models/daytonaViews.ts";

export function useImages() {
  const resource = useLoadedResource(daytonaReadService.imageCatalog);
  const data = useMemo(
    () =>
      resource.data
        ? {
            rows: imageListService.rows(
              resource.data.images,
              resource.data.allowedImages,
            ) satisfies ImageRow[],
          }
        : null,
    [resource.data],
  );
  return { ...resource, data };
}

export function useUsage() {
  const resource = useLoadedResource(daytonaReadService.usage);
  const view = useMemo<UsageView | null>(
    () => (resource.data ? usageService.view(resource.data) : null),
    [resource.data],
  );
  return { ...resource, data: view };
}
