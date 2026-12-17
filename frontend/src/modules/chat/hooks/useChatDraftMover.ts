import { chatComposerSessionStore } from "@/modules/chat/state/persistent/composerSessionStore.ts";

/** Carries the text typed in one chat over to another, reading it when called. */
export function useChatDraftMover(): (from: string, to: string) => void {
  return moveDraft;
}

function moveDraft(from: string, to: string): void {
  chatComposerSessionStore.getState().moveDraft(from, to);
}
