import { useEffect, useMemo, useState } from "preact/hooks";
import { daytonaReadService } from "@/modules/daytona/services/daytonaReadService.ts";
import { createSandboxService } from "@/modules/daytona/services/createSandboxService.ts";
import { createSandboxCreateSubmission } from "@/modules/daytona/state/memory/sandboxCreate.ts";
import { useLoadedResource } from "@/modules/daytona/hooks/useLoadedResource.ts";
import { useSandboxRelations } from "@/modules/daytona/hooks/useSandboxRelations.ts";
import type { Sandbox } from "@/modules/daytona/models/daytona.ts";
import type {
  CreateField,
  CreateFormValues,
  ImageChoices,
} from "@/modules/daytona/models/daytonaViews.ts";
import type { CreateContextData } from "@/modules/daytona/services/daytonaReadService.ts";

export interface CreateSandboxForm {
  loading: boolean;
  loadError: string | null;
  retryLoad: () => Promise<void>;
  context: CreateContextData | null;
  /** Null until the limits arrive and set the defaults. */
  values: CreateFormValues | null;
  choices: ImageChoices | null;
  projects: { id: string; name: string }[];
  /** Messages to show now: touched fields, or all after a submit attempt. */
  errors: Partial<Record<CreateField, string>>;
  /** False only while the form cannot be sent at all; invalid input is reported on submit. */
  canSubmit: boolean;
  submitting: boolean;
  /** A definite refusal from the server. */
  refusal: string | null;
  /** The server may or may not have created the sandbox; kept once set. */
  unconfirmed: { message?: string } | null;
  /** Counts answers that call for attention, so the dialog can move focus. */
  answers: number;
  setValue: (field: CreateField, value: string) => void;
  touch: (field: CreateField) => void;
  /** Resolves to the first invalid field when nothing was sent. */
  submit: () => Promise<CreateField | null>;
  /** Called when the dialog closes, for the list to catch up on an unconfirmed create. */
  settle: () => void;
}

/** The create dialog's form: limits and images in, one request out. */
export function useCreateSandbox(
  onCreated: (sandbox: Sandbox) => void,
  onUnconfirmedClose: () => void,
): CreateSandboxForm {
  const resource = useLoadedResource(daytonaReadService.createContext);
  const { projects } = useSandboxRelations();
  const [submission] = useState(createSandboxCreateSubmission);
  const [values, setValues] = useState<CreateFormValues | null>(null);
  const [touched, setTouched] = useState<Set<CreateField>>(new Set());
  const [attempted, setAttempted] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [refusal, setRefusal] = useState<string | null>(null);
  const [unconfirmed, setUnconfirmed] = useState<{ message?: string } | null>(
    null,
  );
  const [answers, setAnswers] = useState(0);
  const context = resource.data;

  useEffect(() => {
    if (context) setValues(createSandboxService.initialValues(context.limits));
  }, [context]);

  const choices = useMemo(
    () =>
      context
        ? createSandboxService.imageChoices(context.limits, context.images)
        : null,
    [context],
  );
  const checked = useMemo(
    () =>
      context && values && choices
        ? createSandboxService.validate(values, context.limits, choices)
        : null,
    [context, values, choices],
  );

  const errors: Partial<Record<CreateField, string>> = {};
  for (const [field, message] of Object.entries(checked?.errors ?? {}))
    if (attempted || touched.has(field as CreateField))
      errors[field as CreateField] = message;

  const submit = async (): Promise<CreateField | null> => {
    setAttempted(true);
    if (!checked || !context || choices?.unavailable) return null;
    if (!checked.request)
      return createSandboxService.firstInvalid(checked.errors);
    setSubmitting(true);
    setRefusal(null);
    const project = projects.find((item) => item.id === values?.projectId);
    const result = await submission.submit(checked.request, project?.name);
    // Another submit is still running, so this one must change nothing.
    if (result.kind === "busy") return null;
    setSubmitting(false);
    if (result.kind === "created") {
      onCreated(result.sandbox);
      return null;
    }
    // A refusal on a retry leaves the earlier request unconfirmed.
    if (result.kind === "definite") setRefusal(result.message);
    else setUnconfirmed({ message: result.message });
    setAnswers((count) => count + 1);
    return null;
  };

  return {
    loading: resource.loading || (Boolean(context) && !values),
    loadError: resource.error,
    retryLoad: resource.reload,
    context,
    values,
    choices,
    projects,
    errors,
    canSubmit: !choices?.unavailable,
    submitting,
    refusal,
    unconfirmed,
    answers,
    setValue: (field, value) => {
      setValues((current) =>
        current ? { ...current, [field]: value } : current,
      );
      setTouched((current) => new Set(current).add(field));
      setRefusal(null);
    },
    touch: (field) => setTouched((current) => new Set(current).add(field)),
    submit,
    settle: () => {
      if (unconfirmed) onUnconfirmedClose();
    },
  };
}
