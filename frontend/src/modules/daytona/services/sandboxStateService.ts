import {
  ALL_STATES_FILTER,
  STATE_FILTER_GROUPS,
  STATE_LABELS,
  STATE_TONES,
  TRANSITIONAL_STATES,
  UNKNOWN_STATE_FILTER,
} from "@/modules/daytona/constants/daytona.ts";
import type { StateTone } from "@/modules/daytona/constants/daytona.ts";

class SandboxStateService {
  /** A state this client does not know shows as its own name. */
  label(state: string): string {
    return STATE_LABELS[state] ?? (state || "Unknown");
  }

  tone(state: string): StateTone {
    return STATE_TONES[state] ?? "idle";
  }

  isTransitional(state: string): boolean {
    return TRANSITIONAL_STATES.includes(state);
  }

  /** The filter choice a state belongs to; unrecognised states count as unknown. */
  filterId(state: string): string {
    return (
      STATE_FILTER_GROUPS.find((group) => group.states.includes(state))?.id ??
      UNKNOWN_STATE_FILTER
    );
  }

  filterOptions(): { value: string; label: string }[] {
    return [
      { value: ALL_STATES_FILTER, label: "All states" },
      ...STATE_FILTER_GROUPS.map((group) => ({
        value: group.id,
        label: group.label,
      })),
      { value: UNKNOWN_STATE_FILTER, label: "Unknown" },
    ];
  }
}

export const sandboxStateService = new SandboxStateService();
