import {
  hasVisibleAssistantContent,
  promptTimeBefore,
  showTerminalTurnStatus,
  showTurnActivity,
} from "@/modules/chat/services/turnVisibility.ts";

const turnVisibility = {
  hasVisibleAssistantContent,
  promptTimeBefore,
  showTerminalTurnStatus,
  showTurnActivity,
};

export function useTurnVisibility() {
  return turnVisibility;
}
