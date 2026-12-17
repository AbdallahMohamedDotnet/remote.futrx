import type { ChatMeta, CreateChatInput } from "@/modules/chat/models/chat.ts";

export interface DaytonaChatStarterPorts {
  create: (input: CreateChatInput) => Promise<ChatMeta>;
  /** Carries the draft typed now from the old chat to the new one. */
  moveDraft: (fromChatId: string, toChatId: string) => void;
  open: (chat: ChatMeta) => void;
  removeEmpty: (chatId: string) => Promise<unknown>;
}

/**
 * Starts a chat in Daytona from an empty one: creates it, carries the draft
 * over, opens it, and only then removes the empty chat, and only when this tab
 * made that chat, so a chat someone else may be using is never touched.
 */
export class DaytonaChatStarter {
  private readonly ports: DaytonaChatStarterPorts;
  private readonly createdHere = new Set<string>();
  private pending: Promise<ChatMeta> | null = null;

  constructor(ports: DaytonaChatStarterPorts) {
    this.ports = ports;
  }

  /** Remembers a chat this tab created, so its empty twin may be removed. */
  markCreated = (chatId: string): void => {
    this.createdHere.add(chatId);
  };

  /** A second call while one is under way gets the same chat, not a new one. */
  start = (input: CreateChatInput, emptyChatId: string): Promise<ChatMeta> => {
    this.pending ??= this.run(input, emptyChatId).finally(() => {
      this.pending = null;
    });
    return this.pending;
  };

  private async run(
    input: CreateChatInput,
    emptyChatId: string,
  ): Promise<ChatMeta> {
    const chat = await this.ports.create(input);
    this.ports.moveDraft(emptyChatId, chat.id);
    this.ports.open(chat);
    if (this.createdHere.has(emptyChatId)) {
      // The server refuses unless the chat is still empty; either way the
      // new chat is already open, so a refusal is not worth a word.
      void this.ports.removeEmpty(emptyChatId).catch(() => {});
    }
    return chat;
  }
}
