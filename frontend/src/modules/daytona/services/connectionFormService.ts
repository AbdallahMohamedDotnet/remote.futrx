import { LOCAL_HOSTS } from "@/modules/daytona/constants/daytona.ts";
import type {
  DaytonaConnection,
  DaytonaConnectionInput,
} from "@/modules/daytona/models/daytona.ts";
import type { ConnectionDraft } from "@/modules/daytona/models/daytonaViews.ts";

export interface ConnectionPlan {
  errors: { apiUrl?: string; apiKey?: string };
  /** The key is required again because the address changed. */
  keyRequiredForUrl: boolean;
  /** What to send, or null when there is nothing to save yet. */
  input: DaytonaConnectionInput | null;
}

class ConnectionFormService {
  toDraft(saved: DaytonaConnection): ConnectionDraft {
    return { apiUrl: saved.apiUrl, apiKey: "" };
  }

  /** https only, except for a server on this machine. */
  urlError(value: string): string | null {
    const text = value.trim();
    if (!text) return "Enter the Daytona API address.";
    let url: URL;
    try {
      url = new URL(text);
    } catch {
      return "Enter a full address such as https://api.daytona.com.";
    }
    if (url.protocol === "https:") return null;
    if (url.protocol === "http:" && LOCAL_HOSTS.includes(url.hostname))
      return null;
    return "Use an https:// address. http:// is allowed only for localhost.";
  }

  /**
   * Sends only what changed. A new address needs the key again, so a saved
   * key is never silently pointed at a server it was not issued for.
   */
  plan(saved: DaytonaConnection, draft: ConnectionDraft): ConnectionPlan {
    const apiUrl = draft.apiUrl.trim();
    const apiKey = draft.apiKey.trim();
    const urlChanged = apiUrl !== saved.apiUrl;
    const keyRequiredForUrl = urlChanged && saved.keySet;
    const errors: ConnectionPlan["errors"] = {};
    const urlProblem = this.urlError(draft.apiUrl);
    if (urlProblem) errors.apiUrl = urlProblem;
    if (!apiKey && (keyRequiredForUrl || !saved.keySet))
      errors.apiKey = keyRequiredForUrl
        ? "Enter the API key again to use a new address."
        : "Enter the API key.";
    const changed = urlChanged || apiKey !== "";
    if (!changed || Object.keys(errors).length > 0)
      return { errors, keyRequiredForUrl, input: null };
    return {
      errors,
      keyRequiredForUrl,
      input: {
        ...(urlChanged ? { apiUrl } : {}),
        ...(apiKey ? { apiKey } : {}),
      },
    };
  }

  /** Whether the form differs from what is saved, so a test would not reflect it. */
  isDirty(saved: DaytonaConnection, draft: ConnectionDraft): boolean {
    return draft.apiUrl.trim() !== saved.apiUrl || draft.apiKey.trim() !== "";
  }

  keyHint(saved: DaytonaConnection): string {
    return saved.keySet
      ? `${saved.keyHint ? `The saved key ends in \u201c${saved.keyHint}\u201d.` : "A key is saved."} Leave blank to keep it.`
      : "Paste an API key from the Daytona dashboard.";
  }
}

export const connectionFormService = new ConnectionFormService();
