import type { DaytonaImage } from "@/modules/daytona/models/daytona.ts";
import type { ImageRow } from "@/modules/daytona/models/daytonaViews.ts";

export const imageListService = {
  /**
   * An empty allow list allows every image. When the limits could not be
   * read, whether an image is allowed is unknown and the column is left out.
   */
  rows(images: DaytonaImage[], allowedImages: string[] | null): ImageRow[] {
    return images.map((image) => ({
      id: image.id,
      name: image.name,
      status: image.status.charAt(0).toUpperCase() + image.status.slice(1),
      platform: image.platform,
      isDefault: Boolean(image.default),
      allowed:
        allowedImages === null
          ? null
          : allowedImages.length === 0 || allowedImages.includes(image.name),
    }));
  },
};
