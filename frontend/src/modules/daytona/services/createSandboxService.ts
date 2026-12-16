import { ApiError } from "@/core/errors/apiError.ts";
import {
  CPU_STEP,
  CREATE_DEFAULTS,
  CREATE_FIELD_ORDER,
  DEFAULT_IMAGE_VALUE,
  NO_PROJECT_VALUE,
  SANDBOX_NAME_MAX,
  SANDBOX_NAME_PATTERN,
} from "@/modules/daytona/constants/daytona.ts";
import type {
  CreateSandboxRequest,
  DaytonaImage,
  DaytonaLimits,
} from "@/modules/daytona/models/daytona.ts";
import type {
  CreateContext,
  CreateField,
  CreateFormValues,
  CreateOutcome,
  ImageChoices,
} from "@/modules/daytona/models/daytonaViews.ts";
import { requestOutcomeService } from "@/modules/daytona/services/requestOutcomeService.ts";
import { sandboxFormatService } from "@/modules/daytona/services/sandboxFormatService.ts";

const DECIMAL = /^\d+(\.\d+)?$/;
const WHOLE = /^\d+$/;

class CreateSandboxService {
  initialValues(limits: DaytonaLimits): CreateFormValues {
    return {
      name: "",
      image: DEFAULT_IMAGE_VALUE,
      cpu: String(Math.min(CREATE_DEFAULTS.cpu, limits.maxCpu)),
      memoryGiB: String(
        Math.min(CREATE_DEFAULTS.memoryGiB, limits.maxMemoryGiB),
      ),
      diskGiB: String(Math.min(CREATE_DEFAULTS.diskGiB, limits.maxDiskGiB)),
      idleMinutes: limits.idleMinutes > 0 ? String(limits.idleMinutes) : "",
      projectId: NO_PROJECT_VALUE,
    };
  }

  /**
   * An empty allow list lets any image of the Daytona project through, so the
   * image is optional and the server's default applies. Otherwise only listed
   * images are offered and one must be chosen.
   */
  imageChoices(limits: DaytonaLimits, images: DaytonaImage[]): ImageChoices {
    const restricted = limits.allowedImages.length > 0;
    const offered = restricted
      ? images.filter((image) => limits.allowedImages.includes(image.name))
      : images;
    const options = offered.map((image) => ({
      value: image.name,
      label:
        image.status === "ready"
          ? image.name
          : `${image.name} (${image.status})`,
      disabled: image.status !== "ready",
    }));
    if (!restricted) {
      const standard = images.find((image) => image.default);
      return {
        options: [
          {
            value: DEFAULT_IMAGE_VALUE,
            label: standard
              ? `Default image (${standard.name})`
              : "Default image",
          },
          ...options,
        ],
        required: false,
        unavailable: null,
      };
    }
    const usable = options.some((option) => !option.disabled);
    return {
      options,
      required: true,
      unavailable: usable
        ? null
        : "No allowed image is ready. An administrator must allow an image that is ready.",
    };
  }

  private whole(value: string): number | null {
    return WHOLE.test(value.trim()) ? Number(value.trim()) : null;
  }

  private cpu(value: string, max: number): string | null {
    const text = value.trim();
    if (!DECIMAL.test(text)) return "Enter the number of CPUs.";
    const cpu = Number(text);
    if (cpu < CPU_STEP) return `Use at least ${CPU_STEP}.`;
    if (!Number.isInteger(cpu / CPU_STEP)) return `Use steps of ${CPU_STEP}.`;
    return cpu > max
      ? `The limit is ${sandboxFormatService.number(max)}.`
      : null;
  }

  private gib(value: string, max: number, label: string): string | null {
    const amount = this.whole(value);
    if (amount === null || amount < 1)
      return `Enter a whole number of GiB for ${label}, 1 or more.`;
    return amount > max
      ? `The limit is ${sandboxFormatService.number(max)}.`
      : null;
  }

  validate(
    values: CreateFormValues,
    limits: DaytonaLimits,
    choices: ImageChoices,
  ): {
    errors: Partial<Record<CreateField, string>>;
    request?: CreateSandboxRequest;
  } {
    const errors: Partial<Record<CreateField, string>> = {};
    const name = values.name.trim();
    if (!name) errors.name = "Enter a name.";
    else if (name.length > SANDBOX_NAME_MAX)
      errors.name = `Use ${SANDBOX_NAME_MAX} characters or fewer.`;
    else if (!SANDBOX_NAME_PATTERN.test(name))
      errors.name =
        "Use letters, digits and dashes, starting and ending with a letter or digit.";
    const cpu = this.cpu(values.cpu, limits.maxCpu);
    if (cpu) errors.cpu = cpu;
    const memory = this.gib(values.memoryGiB, limits.maxMemoryGiB, "memory");
    if (memory) errors.memoryGiB = memory;
    const disk = this.gib(values.diskGiB, limits.maxDiskGiB, "disk");
    if (disk) errors.diskGiB = disk;
    const idle = values.idleMinutes.trim();
    const idleMinutes = this.whole(idle);
    if (idle && (idleMinutes ?? 0) < 1)
      errors.idleMinutes = "Use a whole number of minutes, 1 or more.";
    else if (
      idleMinutes !== null &&
      idleMinutes > limits.idleMinutes &&
      limits.idleMinutes > 0
    )
      errors.idleMinutes = `The limit is ${sandboxFormatService.number(limits.idleMinutes)}.`;
    if (choices.required && !values.image) errors.image = "Choose an image.";
    if (Object.keys(errors).length > 0) return { errors };
    // Field order is fixed: the request is compared as text to find retries.
    return {
      errors,
      request: {
        name,
        ...(values.image ? { image: values.image } : {}),
        cpu: Number(values.cpu.trim()),
        memoryGiB: Number(values.memoryGiB.trim()),
        diskGiB: Number(values.diskGiB.trim()),
        ...(idle ? { idleMinutes: Number(idle) } : {}),
        ...(values.projectId ? { projectId: values.projectId } : {}),
      },
    };
  }

  /** The field to bring the user to after an invalid submit. */
  firstInvalid(
    errors: Partial<Record<CreateField, string>>,
  ): CreateField | null {
    return CREATE_FIELD_ORDER.find((field) => errors[field]) ?? null;
  }

  /**
   * A definite answer means the server refused and nothing was created. Any
   * other failure leaves it unknown whether the sandbox exists, so the same
   * request must be repeated with the same key rather than reported as an error.
   */
  outcome(cause: unknown, projectName?: string): CreateOutcome {
    if (!(cause instanceof ApiError)) return { kind: "unconfirmed" };
    if (requestOutcomeService.isUnconfirmed(cause))
      // With no error text the request layer falls back to the bare status.
      return cause.message &&
        cause.message !== String(cause.status) &&
        // Written for API callers; the fixed text already says it.
        !/idempotency-key/i.test(cause.message)
        ? { kind: "unconfirmed", message: cause.message }
        : { kind: "unconfirmed" };
    if (cause.status === 403)
      return {
        kind: "definite",
        message: projectName
          ? `You do not have permission to run sandboxes in ${projectName}. Choose another project or ask an administrator for access.`
          : "You do not have permission to create a sandbox without a project.",
      };
    return { kind: "definite", message: cause.message };
  }
}

export const createSandboxService = new CreateSandboxService();
