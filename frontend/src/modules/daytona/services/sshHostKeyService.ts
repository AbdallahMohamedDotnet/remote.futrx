import type {
  DaytonaSshHostKey,
  SshHostKeyConfirmation,
  SshHostKeyStatus,
} from "@/modules/daytona/models/daytona.ts";
import type { HostKeyEntry } from "@/modules/daytona/models/daytonaViews.ts";

const RANK: Record<SshHostKeyStatus, number> = {
  changed: 0,
  pending: 1,
  confirmed: 2,
};

const LABELS: Record<SshHostKeyStatus, string> = {
  changed: "Changed",
  pending: "Not confirmed",
  confirmed: "Confirmed",
};

class SshHostKeyService {
  /** A status this version does not know counts as not confirmed, never as trusted. */
  private status(value: string): SshHostKeyStatus {
    return value === "confirmed" || value === "changed" ? value : "pending";
  }

  id(key: { host: string; port: number }): string {
    return `${key.host}:${key.port}`;
  }

  /** Changed keys first, then the ones waiting for a decision, then the rest. */
  entries(saved: DaytonaSshHostKey[]): HostKeyEntry[] {
    return saved
      .map((key, index) => {
        const status = this.status(key.status);
        return {
          index,
          entry: {
            id: this.id(key),
            host: key.host,
            port: key.port,
            address: this.id(key),
            fingerprint: key.fingerprint,
            previousFingerprint: key.previousFingerprint,
            status,
            statusLabel: LABELS[status],
          },
        };
      })
      .sort(
        (a, b) =>
          RANK[a.entry.status] - RANK[b.entry.status] || a.index - b.index,
      )
      .map(({ entry }) => entry);
  }

  /** Exactly what the entry showed, so the server can refuse a key that moved on. */
  confirmation(entry: HostKeyEntry): SshHostKeyConfirmation {
    return {
      host: entry.host,
      port: entry.port,
      fingerprint: entry.fingerprint,
    };
  }

  /** The wording of the confirmation dialog for one entry. */
  dialog(entry: HostKeyEntry): {
    title: string;
    lead: string;
    confirmLabel: string;
    tone: "danger" | "neutral";
  } {
    if (entry.status === "changed")
      return {
        title: "Confirm the new host key",
        lead: "Chats in Daytona stay blocked until you confirm. Confirm only if you checked this fingerprint with Daytona, because someone intercepting the connection would show a different key.",
        confirmLabel: "Confirm the new key",
        tone: "danger",
      };
    return {
      title: "Confirm this host key",
      lead: "Chats in Daytona will connect to this host with this key. Confirm only if the fingerprint matches the one Daytona publishes or gave you.",
      confirmLabel: "Confirm this key",
      tone: "neutral",
    };
  }
}

export const sshHostKeyService = new SshHostKeyService();
