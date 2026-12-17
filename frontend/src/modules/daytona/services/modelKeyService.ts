import { MODEL_KEY_PROVIDERS } from "@/modules/daytona/constants/daytona.ts";
import type {
  DaytonaModelKey,
  ModelKeyProvider,
} from "@/modules/daytona/models/daytona.ts";
import type { ModelKeyRow } from "@/modules/daytona/models/daytonaViews.ts";

class ModelKeyService {
  /** One row per provider, in a fixed order, whatever the server listed. */
  rows(saved: DaytonaModelKey[]): ModelKeyRow[] {
    return MODEL_KEY_PROVIDERS.map(({ provider, label, agent }) => {
      const key = saved.find((entry) => entry.provider === provider);
      if (!key?.keySet)
        return { provider, label, agent, keySet: false, summary: "Not set" };
      return {
        provider,
        label,
        agent,
        keySet: true,
        summary: key.keyHint
          ? `The saved key ends in “${key.keyHint}”`
          : "A key is saved",
        updatedAt: key.updatedAt,
      };
    });
  }

  /** The key to send, or null while there is nothing but blanks. */
  prepare(typed: string): string | null {
    return typed.trim() || null;
  }

  /** The text of the confirmation before a key is removed. */
  removal(provider: ModelKeyProvider): { title: string; message: string } {
    const { label, agent } =
      MODEL_KEY_PROVIDERS.find((entry) => entry.provider === provider) ??
      MODEL_KEY_PROVIDERS[0];
    return {
      title: `Remove the ${label} key`,
      message:
        `${agent} stops working in Daytona. Remote removes this key from its Daytona sandboxes and deletes it in Daytona. ` +
        `Chats that need it stop working until a new key is saved, and keep their history. The key itself stays valid at ${label} until you revoke it there.`,
    };
  }
}

export const modelKeyService = new ModelKeyService();
