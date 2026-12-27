// COPIED from EraChat (web/src/lib) by web/scripts/share-core.ts. Change it there, not here.
import type { Message } from './types';

/**
 * Merges messages into a conversation's list: dedupes by server id (message.new is also echoed to the
 * sender's devices), replaces a pending local copy sharing the same client_message_id, orders by seq
 * (pending ones last, in send order).
 */
export function mergeMessages(list: Message[], incoming: Message[]): Message[] {
  const byId = new Map<string, Message>();
  const pending: Message[] = [];
  const confirmedClientIds = new Set(incoming.filter((m) => !m.pending).map((m) => m.client_message_id));
  for (const m of list) {
    if (m.pending) { if (!confirmedClientIds.has(m.client_message_id)) pending.push(m); }
    else byId.set(m.id, m);
  }
  for (const m of incoming) {
    if (m.pending) { if (!pending.some((p) => p.client_message_id === m.client_message_id)) pending.push(m); }
    else byId.set(m.id, m);
  }
  return [...[...byId.values()].sort((a, b) => a.seq - b.seq), ...pending];
}

export const lastSeq = (list: Message[]) => list.reduce((n, m) => (m.pending ? n : Math.max(n, m.seq)), 0);

/** The choices for disappearing messages: days -> what to call it. */
export const TIMERS: [days: number, label: string][] = [[0, 'Mati'], [1, '24 jam'], [7, '7 hari'], [90, '90 hari']];
export const timerLabel = (days = 0) => TIMERS.find(([d]) => d === days)?.[1] ?? `${days} hari`;

/** Unread bookkeeping of one conversation: what the last server list said, plus what happened around it. */
export interface UnreadState {
  count: number; upTo: number; // the server's unread count, which covers messages up to this seq
  read: number; // I have read up to this seq (on any device)
  live: Set<number>; // seqs of incoming messages seen as live events
}

/** A live event and a list refresh overlap in either order, so a message counts once: by the list if it covers it, else by its event. */
export function unreadOf(u: UnreadState): number {
  const listed = Math.min(u.count, Math.max(0, u.upTo - u.read));
  return listed + [...u.live].filter((s) => s > Math.max(u.upTo, u.read)).length;
}

/** One line for a message: its text, or what kind of file it carries (with the caption, if any). */
export function summary(text: string, mime?: string): string {
  if (!mime) return text;
  const kind = mime.startsWith('image/') ? '📷 Foto' : mime.startsWith('video/') ? '🎥 Video' : mime.startsWith('audio/') ? '🎤 Audio' : '📄 Dokumen';
  return text ? `${kind} · ${text}` : kind;
}

/** Messages as plain text, one per line, for copying and exporting: "[24/09/26, 15.33] Raka: halo". */
export const transcript = (ms: { at: string; who: string; text: string }[]) =>
  ms.map((m) => `[${new Date(m.at).toLocaleString('id-ID', { dateStyle: 'short', timeStyle: 'short' })}] ${m.who}: ${m.text}`).join('\n');

/** Status of my message from the peer's receipt cursors (direct chats). */
export function status(m: Message, deliveredSeq: number, readSeq: number): 'sending' | 'failed' | 'sent' | 'delivered' | 'read' {
  if (m.failed) return 'failed';
  if (m.pending) return 'sending';
  return m.seq <= readSeq ? 'read' : m.seq <= deliveredSeq ? 'delivered' : 'sent';
}
