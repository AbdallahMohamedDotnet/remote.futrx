import type { ComponentChildren } from "preact";
import { useEffect, useRef } from "preact/hooks";
import { useCreateSandbox } from "@/modules/daytona/hooks/useCreateSandbox.ts";
import {
  INPUT_CLASS,
  NO_PROJECT_VALUE,
  SANDBOX_NAME_HINT,
} from "@/modules/daytona/constants/daytona.ts";
import type { Sandbox } from "@/modules/daytona/models/daytona.ts";
import type { CreateField } from "@/modules/daytona/models/daytonaViews.ts";
import { DaytonaNotice } from "@/modules/daytona/ui/DaytonaNotice.tsx";
import { Loader } from "@/core/ui/icons.tsx";
import { Modal } from "@/core/ui/Modal.tsx";
import { Select } from "@/core/ui/Select.tsx";

const FIELD_IDS: Record<CreateField, string> = {
  name: "sandbox-name",
  image: "sandbox-image",
  cpu: "sandbox-cpu",
  memoryGiB: "sandbox-memory",
  diskGiB: "sandbox-disk",
  idleMinutes: "sandbox-idle",
  projectId: "sandbox-project",
};

function FieldRow({
  id,
  label,
  hint,
  error,
  children,
}: {
  id: string;
  label: string;
  hint?: string;
  error?: string;
  children: ComponentChildren;
}) {
  return (
    <div class="flex flex-col gap-1.5">
      <label for={id} class="text-xs text-ink-300">
        {label}
      </label>
      {children}
      {error ? (
        <div id={`${id}-message`} class="text-xs text-accent-red">
          {error}
        </div>
      ) : (
        hint && (
          <div id={`${id}-message`} class="text-xs text-ink-400">
            {hint}
          </div>
        )
      )}
    </div>
  );
}

/** Mounted only while open, so every opening starts with a fresh form and key. */
export function CreateSandboxDialog({
  onClose,
  onCreated,
  onUnconfirmedClose,
}: {
  onClose: () => void;
  onCreated: (sandbox: Sandbox) => void;
  onUnconfirmedClose: () => void;
}) {
  const form = useCreateSandbox(onCreated, onUnconfirmedClose);
  const nameRef = useRef<HTMLInputElement>(null);
  const answerRef = useRef<HTMLDivElement>(null);
  const ready = form.values !== null && form.context !== null;

  useEffect(() => {
    if (!ready) return;
    const timer = setTimeout(() => nameRef.current?.focus(), 60);
    return () => clearTimeout(timer);
  }, [ready]);

  // After a refusal or an unconfirmed result the fields may be locked or
  // unchanged, so the message is where attention goes.
  useEffect(() => {
    if (form.answers > 0) answerRef.current?.focus();
  }, [form.answers]);

  const close = () => {
    form.settle();
    onClose();
  };
  const locked = form.submitting || Boolean(form.unconfirmed);
  const limits = form.context?.limits;
  const hints: Partial<Record<CreateField, string>> = {
    name: SANDBOX_NAME_HINT,
    image:
      form.choices?.unavailable ??
      (form.choices?.required
        ? "Only images an administrator allowed are listed."
        : undefined),
    cpu: limits && `Up to ${limits.maxCpu}, in steps of 0.5`,
    memoryGiB: limits && `Up to ${limits.maxMemoryGiB}`,
    diskGiB: limits && `Up to ${limits.maxDiskGiB}`,
    idleMinutes: limits?.idleMinutes
      ? `Up to ${limits.idleMinutes}. Minutes without activity before the sandbox pauses.`
      : "Minutes without activity before the sandbox pauses.",
  };
  const described = (field: CreateField, id: string) =>
    form.errors[field] || hints[field] ? `${id}-message` : undefined;
  const props = (field: CreateField, id: string) => ({
    id,
    "aria-invalid": form.errors[field] ? true : undefined,
    "aria-describedby": described(field, id),
    disabled: locked,
    onBlur: () => form.touch(field),
  });
  const input = (field: CreateField) => (event: Event) =>
    form.setValue(field, (event.currentTarget as HTMLInputElement).value);

  return (
    <Modal
      open
      titleId="create-sandbox-title"
      title="New sandbox"
      subtitle="Starts a cloud sandbox in Daytona."
      busy={form.submitting}
      onClose={close}
      footer={
        <>
          <button
            type="button"
            class="btn btn-secondary"
            disabled={form.submitting}
            onClick={close}
          >
            {form.unconfirmed ? "Close" : "Cancel"}
          </button>
          <button
            type="submit"
            form="create-sandbox-form"
            class="btn btn-primary"
            disabled={!ready || form.submitting || !form.canSubmit}
          >
            {form.submitting && <Loader class="h-3.5 w-3.5 animate-spin" />}
            {form.submitting
              ? "Creating…"
              : form.unconfirmed
                ? "Try again"
                : "Create sandbox"}
          </button>
        </>
      }
    >
      {form.loading && (
        <div role="status" class="text-[13px] text-ink-300">
          Loading limits and images…
        </div>
      )}
      {form.loadError && (
        <DaytonaNotice
          tone="error"
          action={
            <button
              type="button"
              class="btn btn-secondary"
              onClick={() => void form.retryLoad()}
            >
              Retry
            </button>
          }
        >
          {form.loadError}
        </DaytonaNotice>
      )}

      {ready && form.values && limits && form.choices && (
        <form
          id="create-sandbox-form"
          class="flex flex-col gap-3.5"
          noValidate
          onSubmit={(event) => {
            event.preventDefault();
            void form.submit().then((field) => {
              if (field) document.getElementById(FIELD_IDS[field])?.focus();
            });
          }}
        >
          {(form.unconfirmed || form.refusal) && (
            <div ref={answerRef} tabIndex={-1} class="outline-none">
              {form.refusal ? (
                <DaytonaNotice tone="error">
                  {form.refusal}
                  {form.unconfirmed &&
                    " An earlier request may still have created the sandbox."}
                </DaytonaNotice>
              ) : (
                <DaytonaNotice tone="warning">
                  {form.unconfirmed?.message && `${form.unconfirmed.message} `}
                  Daytona did not confirm the request. The sandbox may already
                  exist. Try again to finish the same request; it will not
                  create a second one.
                </DaytonaNotice>
              )}
            </div>
          )}

          <FieldRow
            id="sandbox-name"
            label="Name"
            hint={hints.name}
            error={form.errors.name}
          >
            <input
              {...props("name", "sandbox-name")}
              ref={nameRef}
              value={form.values.name}
              onInput={input("name")}
              autocomplete="off"
              spellcheck={false}
              class={INPUT_CLASS}
            />
          </FieldRow>

          <FieldRow
            id="sandbox-image"
            label={form.choices.required ? "Image" : "Image (optional)"}
            hint={hints.image}
            error={form.errors.image}
          >
            <Select
              value={form.values.image}
              options={form.choices.options}
              id="sandbox-image"
              describedBy={described("image", "sandbox-image")}
              ariaLabel="Image"
              placeholder="Choose an image"
              disabled={locked}
              onChange={(value) => form.setValue("image", value)}
            />
          </FieldRow>

          <div class="grid gap-3 sm:grid-cols-3">
            <FieldRow
              id="sandbox-cpu"
              label="CPU"
              hint={hints.cpu}
              error={form.errors.cpu}
            >
              <input
                {...props("cpu", "sandbox-cpu")}
                type="number"
                inputMode="decimal"
                min={0.5}
                step={0.5}
                max={limits.maxCpu}
                value={form.values.cpu}
                onInput={input("cpu")}
                class={INPUT_CLASS}
              />
            </FieldRow>
            <FieldRow
              id="sandbox-memory"
              label="Memory (GiB)"
              hint={hints.memoryGiB}
              error={form.errors.memoryGiB}
            >
              <input
                {...props("memoryGiB", "sandbox-memory")}
                type="number"
                inputMode="numeric"
                min={1}
                step={1}
                max={limits.maxMemoryGiB}
                value={form.values.memoryGiB}
                onInput={input("memoryGiB")}
                class={INPUT_CLASS}
              />
            </FieldRow>
            <FieldRow
              id="sandbox-disk"
              label="Disk (GiB)"
              hint={hints.diskGiB}
              error={form.errors.diskGiB}
            >
              <input
                {...props("diskGiB", "sandbox-disk")}
                type="number"
                inputMode="numeric"
                min={1}
                step={1}
                max={limits.maxDiskGiB}
                value={form.values.diskGiB}
                onInput={input("diskGiB")}
                class={INPUT_CLASS}
              />
            </FieldRow>
          </div>

          <FieldRow
            id="sandbox-idle"
            label="Idle minutes (optional)"
            hint={hints.idleMinutes}
            error={form.errors.idleMinutes}
          >
            <input
              {...props("idleMinutes", "sandbox-idle")}
              type="number"
              inputMode="numeric"
              min={1}
              step={1}
              value={form.values.idleMinutes}
              onInput={input("idleMinutes")}
              class={INPUT_CLASS}
            />
          </FieldRow>

          <FieldRow id="sandbox-project" label="Project (optional)">
            <Select
              value={form.values.projectId}
              options={[
                { value: NO_PROJECT_VALUE, label: "No project" },
                ...form.projects.map((project) => ({
                  value: project.id,
                  label: project.name,
                })),
              ]}
              id="sandbox-project"
              ariaLabel="Project"
              disabled={locked}
              onChange={(value) => form.setValue("projectId", value)}
            />
          </FieldRow>
        </form>
      )}
    </Modal>
  );
}
