// COPIED from EraChat (web/src/lib) by web/scripts/share-core.ts. Change it there, not here.
import { accessToken, hasStoredSession, onSignedOut, refresh, socketUrl } from './api';

export interface WsEvent { event_id: string; type: string; request_id?: string; data?: any }

/** WebSocket with auth handshake and automatic reconnect (exponential backoff). */
export class Socket {
  private ws: WebSocket | null = null;
  private stopped = false;
  private tries = 0;
  private timer: ReturnType<typeof setTimeout> | undefined;
  ready = false;

  constructor(
    private onEvent: (e: WsEvent) => void,
    private onReady: () => void, // runs after every (re)connect: resync here
    private onState: (ready: boolean) => void,
  ) {}

  connect() {
    this.stopped = false;
    const ws = (this.ws = new WebSocket(socketUrl()));
    ws.onopen = () => ws.send(JSON.stringify({ type: 'auth', data: { token: accessToken() } }));
    ws.onmessage = (ev) => {
      const e: WsEvent = JSON.parse(ev.data);
      if (e.type === 'auth.ok') { this.ready = true; this.tries = 0; this.onState(true); this.onReady(); }
      this.onEvent(e);
    };
    ws.onclose = async (ev) => {
      this.ready = false;
      this.onState(false);
      if (this.stopped || ws !== this.ws) return;
      if (ev.code === 1008 && !(await refresh()) && !hasStoredSession()) return onSignedOut(); // the session was ended elsewhere, e.g. by a new password
      if (this.stopped) return;
      const delay = Math.min(30_000, 500 * 2 ** this.tries++) * (0.5 + Math.random() / 2);
      this.timer = setTimeout(() => this.connect(), delay);
    };
  }

  send(type: string, data: unknown) {
    if (this.ready) this.ws?.send(JSON.stringify({ type, data }));
  }

  close() {
    this.stopped = true;
    clearTimeout(this.timer);
    this.ws?.close();
  }
}
