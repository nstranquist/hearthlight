import type { ClientCommand, ColorName, ServerMessage } from "./types";

type MessageHandler = (message: ServerMessage) => void;
type StatusHandler = (status: "connecting" | "online" | "offline") => void;

export class TownConnection {
  private socket: WebSocket | undefined;
  private stopped = false;
  private retry = 0;
  private retryTimer = 0;
  private messageHandlers = new Set<MessageHandler>();
  private statusHandlers = new Set<StatusHandler>();

  constructor(
    private name: string,
    private color: ColorName,
  ) {}

  onMessage(handler: MessageHandler): () => void {
    this.messageHandlers.add(handler);
    return () => this.messageHandlers.delete(handler);
  }

  onStatus(handler: StatusHandler): () => void {
    this.statusHandlers.add(handler);
    return () => this.statusHandlers.delete(handler);
  }

  connect(): void {
    this.stopped = false;
    void this.open();
  }

  stop(): void {
    this.stopped = true;
    window.clearTimeout(this.retryTimer);
    this.socket?.close(1000, "leaving town");
    this.socket = undefined;
  }

  send(command: ClientCommand): boolean {
    if (this.socket?.readyState !== WebSocket.OPEN) return false;
    this.socket.send(JSON.stringify(command));
    return true;
  }

  private async open(): Promise<void> {
    if (this.stopped) return;
    this.emitStatus("connecting");
    try {
      const response = await fetch("/api/session", {
        cache: "no-store",
        credentials: "same-origin",
      });
      if (!response.ok)
        throw new Error(`session initialization returned ${response.status}`);
    } catch (error) {
      console.warn("Guest session initialization failed", error);
      this.scheduleReconnect();
      return;
    }
    if (this.stopped) return;
    const scheme = location.protocol === "https:" ? "wss" : "ws";
    const parameters = new URLSearchParams({
      name: this.name,
      color: this.color,
    });
    const socket = new WebSocket(
      `${scheme}://${location.host}/ws?${parameters}`,
    );
    this.socket = socket;

    socket.addEventListener("open", () => {
      this.retry = 0;
      this.emitStatus("online");
    });
    socket.addEventListener("message", (event) => {
      try {
        const message = JSON.parse(String(event.data)) as ServerMessage;
        for (const handler of this.messageHandlers) handler(message);
      } catch (error) {
        console.warn("Ignored malformed town message", error);
      }
    });
    socket.addEventListener("close", () => this.reconnect(socket));
    socket.addEventListener("error", () => socket.close());
  }

  private reconnect(closedSocket: WebSocket): void {
    if (closedSocket !== this.socket || this.stopped) return;
    this.socket = undefined;
    this.scheduleReconnect();
  }

  private scheduleReconnect(): void {
    if (this.stopped) return;
    this.emitStatus("offline");
    const delay = Math.min(10_000, 600 * 2 ** this.retry) + Math.random() * 250;
    this.retry += 1;
    this.retryTimer = window.setTimeout(() => void this.open(), delay);
  }

  private emitStatus(status: "connecting" | "online" | "offline"): void {
    for (const handler of this.statusHandlers) handler(status);
  }
}
