import { useEffect, useRef, useState } from "preact/hooks";
import type { DeleteResult } from "@/modules/daytona/models/daytonaViews.ts";
import { AlertCircle, Loader } from "@/core/ui/icons.tsx";
import { Modal } from "@/core/ui/Modal.tsx";

/** Deleting needs the exact name typed, like deleting a project. */
export function DeleteSandboxDialog({
  name,
  onClose,
  onDelete,
}: {
  name: string;
  onClose: () => void;
  onDelete: () => Promise<DeleteResult>;
}) {
  const [typed, setTyped] = useState("");
  const [deleting, setDeleting] = useState(false);
  const [error, setError] = useState("");
  const inputRef = useRef<HTMLInputElement>(null);
  const confirmed = typed === name;

  // The input is disabled during the request, so a refusal hands it focus back.
  useEffect(() => {
    if (error) inputRef.current?.focus();
  }, [error]);

  const submit = async () => {
    if (!confirmed || deleting) return;
    setDeleting(true);
    setError("");
    const result = await onDelete();
    setDeleting(false);
    if (result.kind === "failed") setError(result.message);
    // Deleted leaves the page; unconfirmed is reported on the page itself.
    else if (result.kind === "unconfirmed") onClose();
  };

  return (
    <Modal
      open
      titleId="delete-sandbox-title"
      title="Delete sandbox"
      subtitle="This action cannot be undone."
      busy={deleting}
      onClose={onClose}
      footer={
        <>
          <button
            type="button"
            class="btn btn-secondary"
            disabled={deleting}
            onClick={onClose}
          >
            Cancel
          </button>
          <button
            type="button"
            class="btn btn-danger"
            disabled={!confirmed || deleting}
            onClick={() => void submit()}
          >
            {deleting && <Loader class="h-3.5 w-3.5 animate-spin" />}
            {deleting ? "Deleting…" : "Delete sandbox"}
          </button>
        </>
      }
    >
      <div class="rounded-[10px] border border-accent-red/25 bg-accent-red/[0.07] px-3.5 py-3 text-[13px] leading-5 text-ink-200">
        The files in <span class="font-mono text-ink-50">{name}</span> will be
        permanently lost. A chat linked to it keeps its history.
      </div>
      <div class="flex flex-col gap-[7px]">
        <label for="delete-sandbox-confirmation" class="text-xs text-ink-300">
          Type <span class="font-mono text-ink-100">{name}</span> to confirm
        </label>
        <input
          ref={inputRef}
          id="delete-sandbox-confirmation"
          value={typed}
          onInput={(event) => setTyped(event.currentTarget.value)}
          onKeyDown={(event) => {
            if (event.key === "Enter") void submit();
          }}
          autocomplete="off"
          spellcheck={false}
          disabled={deleting}
          class="w-full min-h-9 rounded-[9px] border border-line-strong bg-raised px-3 py-2 font-mono text-sm text-ink-100 outline-none focus:border-accent-red/60"
        />
      </div>
      {error && (
        <div
          role="alert"
          class="flex items-start gap-2.5 rounded-lg border border-accent-red/30 bg-accent-red/[0.08] px-3 py-2.5 text-[13px] text-accent-red"
        >
          <AlertCircle class="mt-0.5 h-4 w-4 flex-none" />
          <div class="break-words">{error}</div>
        </div>
      )}
    </Modal>
  );
}
