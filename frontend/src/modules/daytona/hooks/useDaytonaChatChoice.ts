import { useRef, useState } from "preact/hooks";
import { messageOf } from "@/core/errors/messageOf.ts";
import { useDaytonaChatOptions } from "@/modules/daytona/hooks/useDaytonaChatOptions.ts";
import { chatOptionsService } from "@/modules/daytona/services/chatOptionsService.ts";
import type { RepositoryNotice } from "@/modules/daytona/services/chatOptionsService.ts";
import type { DaytonaChatOptions } from "@/modules/daytona/models/daytona.ts";

export type RunLocation = "remote" | "daytona";

export interface DaytonaChatChoice {
  location: RunLocation;
  setLocation: (location: RunLocation) => void;
  options: DaytonaChatOptions;
  providers: { id: string; label: string }[];
  unavailable: { id: string; label: string; reason: string }[];
  provider: string | null;
  setProvider: (id: string) => void;
  repositoryNotice: RepositoryNotice | null;
  shortCommit: string;
  keySentence: string;
  secretsSentence: string;
  checking: boolean;
  checkError: string | null;
  checkAgain: () => void;
  starting: boolean;
  startError: string | null;
  /** Why Start is disabled, or null when it can go. */
  startBlock: string | null;
  start: () => void;
  /** Set while Daytona is chosen: the chat on screen must not be sent to. */
  composerBlockedReason?: string;
}

export const CHOOSE_START_REASON = "Choose Start in Daytona first";

/**
 * The "Run in" choice of an empty project chat. It is null, and asks nothing
 * of the screen, unless Daytona can run this project's chats. Remote is chosen
 * for every new chat on purpose; nothing is remembered between chats.
 */
export function useDaytonaChatChoice({
  chatId,
  projectId,
  enabled,
  savedProvider,
  labelOf,
  createDaytonaChat,
}: {
  chatId: string;
  projectId: string | undefined;
  enabled: boolean;
  savedProvider: string;
  labelOf: (provider: string) => string;
  createDaytonaChat: (
    projectId: string,
    provider: string,
    emptyChatId: string,
  ) => Promise<unknown>;
}): DaytonaChatChoice | null {
  const read = useDaytonaChatOptions(projectId, enabled);
  const [location, setLocation] = useState<RunLocation>("remote");
  const [chosen, setChosen] = useState<string | null>(null);
  const [starting, setStarting] = useState(false);
  const [startError, setStartError] = useState<string | null>(null);
  const startingRef = useRef(false);
  const { options } = read;
  // Once the panel is open it stays, even if a new read says Daytona is off.
  if (!enabled || !projectId || !options) return null;
  if (!options.available && location !== "daytona") return null;

  const provider = chatOptionsService.effectiveProvider(
    options,
    chosen,
    savedProvider,
  );
  const startBlock = chatOptionsService.startBlock(options, provider);

  const start = () => {
    if (startingRef.current || startBlock || !provider) return;
    startingRef.current = true;
    setStarting(true);
    setStartError(null);
    createDaytonaChat(projectId, provider, chatId)
      .catch((cause) =>
        setStartError(messageOf(cause, "Could not start the chat in Daytona.")),
      )
      .finally(() => {
        startingRef.current = false;
        setStarting(false);
      });
  };

  return {
    location,
    setLocation,
    options,
    providers: chatOptionsService
      .available(options)
      .map(({ id }) => ({ id, label: labelOf(id) })),
    unavailable: chatOptionsService.unavailable(options).map((entry) => ({
      id: entry.id,
      label: labelOf(entry.id),
      reason: entry.reason || "Not available in Daytona.",
    })),
    provider,
    setProvider: setChosen,
    repositoryNotice: chatOptionsService.repositoryNotice(options.repository),
    shortCommit: chatOptionsService.shortCommit(options.repository.commit),
    keySentence: chatOptionsService.keySentence(provider),
    secretsSentence: chatOptionsService.secretsSentence(
      options.sendsProjectSecrets,
    ),
    checking: read.loading,
    checkError: read.error,
    checkAgain: () => void read.reload(),
    starting,
    startError,
    startBlock,
    start,
    composerBlockedReason:
      location === "daytona" ? CHOOSE_START_REASON : undefined,
  };
}
