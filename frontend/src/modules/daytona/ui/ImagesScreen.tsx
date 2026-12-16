import { useImages } from "@/modules/daytona/hooks/useDaytonaResources.ts";
import { TOUCH_TARGET } from "@/modules/daytona/constants/daytona.ts";
import { DaytonaFrame } from "@/modules/daytona/ui/DaytonaFrame.tsx";
import { DaytonaNotice } from "@/modules/daytona/ui/DaytonaNotice.tsx";
import { EmptyState } from "@/core/ui/EmptyState.tsx";
import { Loader } from "@/core/ui/icons.tsx";
import { Section } from "@/core/ui/Section.tsx";
import { Skeleton } from "@/core/ui/Skeleton.tsx";

function ImagesPanel() {
  const images = useImages();
  const catalog = images.data;
  return (
    <Section
      title="Images"
      description="Images in the Daytona project. Change which are allowed under Connection."
      action={
        <button
          type="button"
          class={`btn btn-secondary ${TOUCH_TARGET}`}
          disabled={images.loading}
          onClick={() => void images.reload()}
        >
          {images.loading && <Loader class="h-3.5 w-3.5 animate-spin" />}
          Refresh
        </button>
      }
      padded
    >
      {images.error && (
        <DaytonaNotice
          tone="error"
          action={
            !catalog ? (
              <button
                type="button"
                class={`btn btn-secondary ${TOUCH_TARGET}`}
                onClick={() => void images.reload()}
              >
                Retry
              </button>
            ) : undefined
          }
        >
          {images.error}
        </DaytonaNotice>
      )}
      {!catalog && images.loading && (
        <div role="status" aria-label="Loading images" class="space-y-2">
          <Skeleton class="h-10 w-full" />
          <Skeleton class="h-10 w-full" />
        </div>
      )}
      {catalog && catalog.rows.length === 0 && (
        <EmptyState text="No images in the Daytona project." />
      )}
      {catalog && catalog.rows.length > 0 && (
        <ul class="overflow-hidden rounded-md border border-line">
          {catalog.rows.map((row) => (
            <li
              key={row.id}
              class="flex flex-wrap items-center gap-x-4 gap-y-1 border-b border-line px-4 py-3 last:border-b-0"
            >
              <span class="min-w-0 basis-full break-all font-mono text-[13px] text-ink-50 sm:flex-1 sm:basis-48">
                {row.name}
              </span>
              <span class="text-[12.5px] text-ink-300">{row.status}</span>
              {row.platform && (
                <span class="text-[12.5px] text-ink-300">
                  Provided by Daytona
                </span>
              )}
              {row.isDefault && (
                <span class="rounded-full border border-line px-2 py-0.5 text-[11px] text-ink-200">
                  Default
                </span>
              )}
              {row.allowed !== null && (
                <span class="text-[12.5px] text-ink-200">
                  {row.allowed ? "Allowed" : "Not allowed"}
                </span>
              )}
            </li>
          ))}
        </ul>
      )}
    </Section>
  );
}

export function ImagesScreen() {
  return (
    <DaytonaFrame section="images">
      <ImagesPanel />
    </DaytonaFrame>
  );
}
