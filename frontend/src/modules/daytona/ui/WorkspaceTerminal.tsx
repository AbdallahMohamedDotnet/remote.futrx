import { useWorkspaceTerminal } from "@/modules/daytona/hooks/useWorkspaceTerminal.ts";

const keys: Record<string, string> = {
  Enter: "\r",
  Backspace: "\x7f",
  ArrowUp: "\x1b[A",
  ArrowDown: "\x1b[B",
  ArrowRight: "\x1b[C",
  ArrowLeft: "\x1b[D",
  Escape: "\x1b",
};

export function WorkspaceTerminal({ id }: { id: string }) {
  const { screen, input, status, reconnect, send } = useWorkspaceTerminal(id);
  const connected = status === "Connected";
  return (
    <div class="space-y-2">
      <div class="flex flex-wrap items-center justify-between gap-2 text-xs text-ink-300">
        <span role="status">{status}</span>
        {status === "Disconnected" ? (
          <button class="btn btn-secondary min-h-10" onClick={reconnect}>
            Reconnect
          </button>
        ) : (
          <span>Leaving Terminal closes this shell.</span>
        )}
      </div>
      <div
        class="rounded-lg bg-black p-3 font-mono text-[13px] text-white"
        onClick={() => input.current?.focus()}
      >
        <pre
          ref={screen}
          aria-label="Terminal output"
          role="log"
          class="h-60 overflow-auto whitespace-pre-wrap break-all leading-5"
        />
        <input
          aria-label="Terminal input"
          ref={input}
          class="min-h-10 w-full border-t border-white/20 bg-transparent"
          placeholder="Type a command…"
          autoCapitalize="off"
          autoComplete="off"
          spellcheck={false}
          readOnly={!connected}
          onKeyDown={(e) => {
            if (!connected || e.isComposing) return;
            const data =
              e.ctrlKey && /^[a-z]$/i.test(e.key)
                ? String.fromCharCode(e.key.toUpperCase().charCodeAt(0) - 64)
                : keys[e.key];
            if (data) {
              e.preventDefault();
              send(data);
            }
          }}
          onInput={(e) => {
            if (!e.isComposing) {
              send(e.currentTarget.value);
              e.currentTarget.value = "";
            }
          }}
          onPaste={(e) => {
            e.preventDefault();
            send(e.clipboardData?.getData("text") ?? "");
          }}
        />
      </div>
      <div class="flex flex-wrap gap-2">
        {[
          ["Ctrl+C", "\x03"],
          ["Tab", "\t"],
          ["Enter", "\r"],
        ].map(([label, data]) => (
          <button
            key={label}
            class="btn btn-secondary min-h-10"
            disabled={!connected}
            onClick={() => {
              send(data);
              input.current?.focus();
            }}
          >
            {label}
          </button>
        ))}
      </div>
    </div>
  );
}
