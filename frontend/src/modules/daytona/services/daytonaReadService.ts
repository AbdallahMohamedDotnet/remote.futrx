import type {
  DaytonaImage,
  DaytonaLimits,
  DaytonaUsage,
} from "@/modules/daytona/models/daytona.ts";
import { daytonaApi } from "@/modules/daytona/transport/http/daytonaApi.ts";

/** What the create dialog needs: the rules and the images to pick from. */
export interface CreateContextData {
  limits: DaytonaLimits;
  images: DaytonaImage[];
}

export interface ImageCatalog {
  images: DaytonaImage[];
  /** Null when the limits cannot be read, so allowed or not is unknown. */
  allowedImages: string[] | null;
}

/** Read-only screens: each load is one call, and the form logic stays elsewhere. */
export const daytonaReadService = {
  async createContext(): Promise<CreateContextData> {
    const [limits, images] = await Promise.all([
      daytonaApi.limits(),
      daytonaApi.images(),
    ]);
    return { limits, images: images.images };
  },

  async imageCatalog(): Promise<ImageCatalog> {
    const [images, limits] = await Promise.all([
      daytonaApi.images(),
      daytonaApi.limits().catch(() => null),
    ]);
    return {
      images: images.images,
      allowedImages: limits ? limits.allowedImages : null,
    };
  },

  usage(): Promise<DaytonaUsage> {
    return daytonaApi.usage();
  },
};
