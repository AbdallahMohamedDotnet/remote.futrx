import { CPU_STEP } from "@/modules/daytona/constants/daytona.ts";
import type { DaytonaLimits } from "@/modules/daytona/models/daytona.ts";
import type {
  LimitsDraft,
  LimitsField,
} from "@/modules/daytona/models/daytonaViews.ts";

const WHOLE = /^\d+$/;
const DECIMAL = /^\d+(\.\d+)?$/;
const DOMAIN =
  /^(\*\.)?[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*$/i;
const IPV4_CIDR =
  /^((25[0-5]|2[0-4]\d|1?\d?\d)\.){3}(25[0-5]|2[0-4]\d|1?\d?\d)\/(3[0-2]|[12]?\d)$/;
const IPV6_CIDR = /^[0-9a-f:.]*:[0-9a-f:.]*\/(12[0-8]|1[01]\d|\d{1,2})$/i;

export interface LimitsValidation {
  errors: Partial<Record<LimitsField, string>>;
  limits?: Omit<DaytonaLimits, "enabled">;
}

class LimitsFormService {
  /** One entry per line: trimmed, blanks dropped, repeats removed. */
  lines(text: string): string[] {
    return [
      ...new Set(
        text
          .split(/\r?\n/)
          .map((line) => line.trim())
          .filter(Boolean),
      ),
    ];
  }

  toDraft(limits: DaytonaLimits): LimitsDraft {
    return {
      maxSandboxesPerUser: String(limits.maxSandboxesPerUser),
      maxSandboxes: String(limits.maxSandboxes),
      maxCpu: String(limits.maxCpu),
      maxMemoryGiB: String(limits.maxMemoryGiB),
      maxDiskGiB: String(limits.maxDiskGiB),
      idleMinutes: String(limits.idleMinutes),
      allowedImages: limits.allowedImages.join("\n"),
      blockAll: limits.network.blockAll,
      allowDomains: limits.network.allowDomains.join("\n"),
      allowCidrs: limits.network.allowCidrs.join("\n"),
      sendProjectSecrets: limits.sendProjectSecrets,
    };
  }

  private whole(draft: string, label: string): string | null {
    return WHOLE.test(draft.trim()) && Number(draft.trim()) >= 1
      ? null
      : `Enter a whole number for ${label}, 1 or more.`;
  }

  private invalidLines(
    text: string,
    valid: (line: string) => boolean,
    noun: string,
  ): string | null {
    const found: string[] = [];
    text.split(/\r?\n/).forEach((raw, index) => {
      const line = raw.trim();
      if (line && !valid(line))
        found.push(`Line ${index + 1}: "${line}" is not a valid ${noun}.`);
    });
    return found.length > 0 ? found.join(" ") : null;
  }

  /** Light syntax checks; the server has the final word. */
  validate(draft: LimitsDraft): LimitsValidation {
    const errors: LimitsValidation["errors"] = {};
    const checks: [LimitsField, string | null][] = [
      [
        "maxSandboxesPerUser",
        this.whole(draft.maxSandboxesPerUser, "sandboxes per user"),
      ],
      ["maxSandboxes", this.whole(draft.maxSandboxes, "sandboxes in total")],
      [
        "maxCpu",
        DECIMAL.test(draft.maxCpu.trim()) &&
        Number(draft.maxCpu) >= CPU_STEP &&
        Number.isInteger(Number(draft.maxCpu) / CPU_STEP)
          ? null
          : `Use ${CPU_STEP} or more, in steps of ${CPU_STEP}.`,
      ],
      ["maxMemoryGiB", this.whole(draft.maxMemoryGiB, "memory")],
      ["maxDiskGiB", this.whole(draft.maxDiskGiB, "disk")],
      ["idleMinutes", this.whole(draft.idleMinutes, "idle minutes")],
    ];
    if (draft.blockAll) {
      checks.push(
        [
          "allowDomains",
          this.invalidLines(
            draft.allowDomains,
            (line) => DOMAIN.test(line),
            "domain",
          ),
        ],
        [
          "allowCidrs",
          this.invalidLines(
            draft.allowCidrs,
            (line) => IPV4_CIDR.test(line) || IPV6_CIDR.test(line),
            "CIDR range",
          ),
        ],
      );
    }
    for (const [field, message] of checks) if (message) errors[field] = message;
    if (Object.keys(errors).length > 0) return { errors };
    return {
      errors,
      limits: {
        maxSandboxesPerUser: Number(draft.maxSandboxesPerUser),
        maxSandboxes: Number(draft.maxSandboxes),
        maxCpu: Number(draft.maxCpu),
        maxMemoryGiB: Number(draft.maxMemoryGiB),
        maxDiskGiB: Number(draft.maxDiskGiB),
        idleMinutes: Number(draft.idleMinutes),
        allowedImages: this.lines(draft.allowedImages),
        // The allow lists only mean something while outbound access is blocked.
        network: draft.blockAll
          ? {
              blockAll: true,
              allowDomains: this.lines(draft.allowDomains),
              allowCidrs: this.lines(draft.allowCidrs),
            }
          : { blockAll: false, allowDomains: [], allowCidrs: [] },
        sendProjectSecrets: draft.sendProjectSecrets,
      },
    };
  }

  /** The document to save: the draft's limits and the saved on/off state. */
  toLimits(draft: LimitsDraft, saved: DaytonaLimits): DaytonaLimits | null {
    const { limits } = this.validate(draft);
    return limits ? { enabled: saved.enabled, ...limits } : null;
  }

  isDirty(draft: LimitsDraft, saved: DaytonaLimits): boolean {
    const next = this.toLimits(draft, saved);
    if (!next) return true;
    return this.fingerprint(next) !== this.fingerprint(this.normalize(saved));
  }

  /** The same text for the same limits, whatever order a server sent keys in. */
  private fingerprint(limits: DaytonaLimits): string {
    return JSON.stringify([
      limits.enabled,
      limits.maxSandboxesPerUser,
      limits.maxSandboxes,
      limits.maxCpu,
      limits.maxMemoryGiB,
      limits.maxDiskGiB,
      limits.idleMinutes,
      limits.allowedImages,
      limits.network.blockAll,
      limits.network.allowDomains,
      limits.network.allowCidrs,
      limits.sendProjectSecrets,
    ]);
  }

  /** Saved lists in the order and form a draft would produce. */
  private normalize(saved: DaytonaLimits): DaytonaLimits {
    return {
      ...saved,
      allowedImages: this.lines(saved.allowedImages.join("\n")),
      network: saved.network.blockAll
        ? {
            blockAll: true,
            allowDomains: this.lines(saved.network.allowDomains.join("\n")),
            allowCidrs: this.lines(saved.network.allowCidrs.join("\n")),
          }
        : { blockAll: false, allowDomains: [], allowCidrs: [] },
    };
  }

  /** Switching the block off drops the allow lists on save. */
  willClearAllowLists(draft: LimitsDraft): boolean {
    return (
      !draft.blockAll &&
      (this.lines(draft.allowDomains).length > 0 ||
        this.lines(draft.allowCidrs).length > 0)
    );
  }

  /** Image names the project offers that the list does not name yet. */
  unlistedImages(draft: LimitsDraft, imageNames: string[]): string[] {
    const listed = new Set(this.lines(draft.allowedImages));
    return [...new Set(imageNames)].filter((name) => !listed.has(name));
  }

  withImage(draft: LimitsDraft, name: string): LimitsDraft {
    return {
      ...draft,
      allowedImages: [...this.lines(draft.allowedImages), name].join("\n"),
    };
  }
}

export const limitsFormService = new LimitsFormService();
