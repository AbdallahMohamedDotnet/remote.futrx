import { useEffect, useRef, useState } from "preact/hooks";
import { workspaceService } from "@/modules/daytona/services/workspaceService.ts";

export function useWorkspaceTerminal(id: string) {
  const screen = useRef<HTMLPreElement>(null);
  const input = useRef<HTMLInputElement>(null);
  const socket = useRef<ReturnType<
    typeof workspaceService.connectTerminal
  > | null>(null);
  const [status, setStatus] = useState("Connecting…");
  const [attempt, retry] = useState(0);
  useEffect(() => {
    const el = screen.current!;
    let transcript = "";
    let frame = 0;
    const resize = () =>
      socket.current?.resize(
        Math.max(1, Math.floor(el.clientWidth / 8)),
        Math.max(1, Math.floor(el.clientHeight / 20)),
      );
    const observer = new ResizeObserver(resize);
    observer.observe(el);
    setStatus("Connecting…");
    el.textContent = "";
    socket.current = workspaceService.connectTerminal(
      id,
      () => {
        setStatus("Connected");
        resize();
        input.current?.focus({ preventScroll: true });
      },
      (chunk) => {
        transcript = (transcript + chunk).slice(-65536);
        if (!frame)
          frame = requestAnimationFrame(() => {
            frame = 0;
            const follow =
              el.scrollHeight - el.scrollTop - el.clientHeight < 24;
            el.textContent = workspaceService.transcript(transcript);
            if (follow) el.scrollTop = el.scrollHeight;
          });
      },
      () => setStatus("Disconnected"),
    );
    return () => {
      observer.disconnect();
      cancelAnimationFrame(frame);
      socket.current?.close();
      socket.current = null;
    };
  }, [id, attempt]);
  return {
    screen,
    input,
    status,
    reconnect: () => retry((i) => i + 1),
    send: (text: string) => socket.current?.send(text),
  };
}
