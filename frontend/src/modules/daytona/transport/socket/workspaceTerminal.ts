import { API_ROUTES } from "@/core/constants/routes.ts";

export function connectTerminal(
  id: string,
  onOpen: () => void,
  output: (text: string) => void,
  onClose: () => void,
) {
  const url = new URL(
    API_ROUTES.daytona.workspace(id, "terminal"),
    location.origin,
  );
  url.protocol = location.protocol === "https:" ? "wss:" : "ws:";
  const socket = new WebSocket(url);
  socket.binaryType = "arraybuffer";
  const decoder = new TextDecoder();
  socket.onopen = onOpen;
  socket.onmessage = (event) =>
    output(decoder.decode(event.data, { stream: true }));
  socket.onclose = onClose;
  return {
    send(text: string) {
      if (socket.readyState !== WebSocket.OPEN) return;
      const bytes = new TextEncoder().encode(text);
      for (let i = 0; i < bytes.length; i += 65536)
        socket.send(bytes.subarray(i, i + 65536));
    },
    resize(cols: number, rows: number) {
      if (socket.readyState === WebSocket.OPEN)
        socket.send(JSON.stringify({ cols, rows }));
    },
    close() {
      socket.onopen = socket.onmessage = socket.onclose = null;
      socket.close();
    },
  };
}
