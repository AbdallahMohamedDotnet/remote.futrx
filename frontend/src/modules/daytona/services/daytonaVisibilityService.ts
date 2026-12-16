import { SECTIONS } from "@/modules/daytona/constants/daytona.ts";
import type {
  DaytonaCan,
  DaytonaSection,
  DaytonaStatus,
} from "@/modules/daytona/models/daytona.ts";
import type {
  AvailabilityDecision,
  FrameView,
} from "@/modules/daytona/models/daytonaViews.ts";
import { daytonaPathService } from "@/core/services/daytonaPathService.ts";

const SECTION_PATHS: Record<DaytonaSection, string> = {
  sandboxes: daytonaPathService.sandboxes,
  images: daytonaPathService.images,
  usage: daytonaPathService.usage,
  connection: daytonaPathService.connection,
};

/**
 * Everything here is a hint for what to show. The server decides what a
 * request may do, so a wrong hint costs a notice, never access.
 */
class DaytonaVisibilityService {
  /** Whether the viewer holds any right besides managing the connection. */
  private holdsOtherRight(can: DaytonaCan): boolean {
    return (
      can.viewAll ||
      can.manageAll ||
      can.create ||
      can.manageImages ||
      can.viewUsage
    );
  }

  /**
   * Settings navigation. The entry shows for whoever may manage the
   * connection, and for anyone with another right once Daytona is connected.
   * A tab opened by direct link stays while it loads or fails, so its heading
   * and a retry have somewhere to render, and for a connected server because
   * project rights alone can own sandboxes. Only a known status redirects.
   * Administrators get no special treatment: only `can` counts.
   */
  availability(
    status: DaytonaStatus | null,
    tabOpen: boolean,
  ): AvailabilityDecision {
    if (!status) return { showEntry: tabOpen, redirect: false };
    const { can } = status;
    const showEntry =
      can.manageConnection ||
      (status.configured && this.holdsOtherRight(can)) ||
      (status.configured && tabOpen);
    return { showEntry, redirect: tabOpen && !showEntry };
  }

  sectionAllowed(section: DaytonaSection, can: DaytonaCan): boolean {
    switch (section) {
      case "sandboxes":
        return true;
      case "images":
        return can.manageImages;
      case "usage":
        return can.viewUsage;
      case "connection":
        return can.manageConnection;
    }
  }

  frame(status: DaytonaStatus, section: DaytonaSection): FrameView {
    const { can } = status;
    const available = SECTIONS.filter((item) =>
      this.sectionAllowed(item.id, can),
    );
    const tabs =
      available.length > 1
        ? available.map((item) => ({
            id: item.id,
            label: item.label,
            href: SECTION_PATHS[item.id],
          }))
        : [];
    const denied = SECTIONS.find((item) => item.id === section)?.denied ?? "";
    let access: FrameView["access"];
    if (!status.configured && section !== "connection")
      access = can.manageConnection ? "connect" : "unavailable";
    else access = this.sectionAllowed(section, can) ? "allowed" : "denied";
    return {
      tabs,
      access,
      denied,
      offNotice:
        status.configured && !status.enabled && section !== "connection",
      canTurnOn: can.manageConnection,
      unreachable:
        status.configured && !status.reachable
          ? status.reason || "Daytona cannot be reached."
          : null,
    };
  }
}

export const daytonaVisibilityService = new DaytonaVisibilityService();
