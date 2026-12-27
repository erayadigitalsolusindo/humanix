// COPIED from EraChat (web/src/lib) by web/scripts/share-core.ts. Change it there, not here.
import type { LogCall, Message } from './types';

export interface CallItem {
  id: string; direction: 'outgoing' | 'incoming'; call_type: 'voice' | 'video';
  status: 'ringing' | 'accepted' | 'ended' | 'rejected' | 'cancelled' | 'missed' | 'failed';
  peer: { id: string; username: string; display_name: string };
  created_at: string; duration_seconds: number;
}

export function fmtDuration(sec: number): string {
  if (sec < 60) return `${sec} dtk`;
  const m = Math.floor(sec / 60), s = sec % 60;
  return m < 60 ? `${m} mnt ${s} dtk` : `${Math.floor(m / 60)} j ${m % 60} mnt`;
}

/** One line a person understands: what happened and from whose side. */
export function describe(c: Pick<CallItem, 'direction' | 'call_type' | 'status' | 'duration_seconds'>): string {
  const kind = c.call_type === 'video' ? 'video' : 'suara';
  switch (c.status) {
    case 'missed': return c.direction === 'incoming' ? `Panggilan ${kind} terlewat` : `Panggilan ${kind} tidak dijawab`;
    case 'rejected': return c.direction === 'incoming' ? `Panggilan ${kind} ditolak` : `Panggilan ${kind} ditolak lawan bicara`;
    case 'cancelled': return c.direction === 'incoming' ? `Panggilan ${kind} dibatalkan penelepon` : `Panggilan ${kind} dibatalkan`;
    case 'failed': return `Panggilan ${kind} gagal`;
    case 'ended': case 'accepted': return `Panggilan ${kind} ${c.direction === 'incoming' ? 'masuk' : 'keluar'}${c.duration_seconds ? ` · ${fmtDuration(c.duration_seconds)}` : ''}`;
    default: return `Panggilan ${kind}`;
  }
}

export const isMissed = (c: CallItem) => c.direction === 'incoming' && c.status === 'missed';

/** The card of a call inside its chat. missed: nobody picked up my phone, so offer to call back. */
export function callCard(c: LogCall, mine: boolean): { title: string; sub: string; missed: boolean } {
  const time = fmtDuration(c.duration_seconds);
  if (c.group) return { title: 'Ruang nongkrong', sub: `${time} · ${c.people} orang`, missed: false };
  const title = `Panggilan ${c.call_type === 'video' ? 'video' : 'suara'}`;
  switch (c.status) {
    case 'missed': return mine ? { title, sub: 'Tidak dijawab', missed: false } : { title: `${title} terlewat`, sub: 'Klik untuk menelepon balik', missed: true };
    case 'rejected': return { title, sub: 'Ditolak', missed: false };
    case 'cancelled': return { title, sub: mine ? 'Dibatalkan' : 'Dibatalkan penelepon', missed: false };
    case 'failed': return { title, sub: c.duration_seconds ? `Terputus · ${time}` : 'Gagal tersambung', missed: false };
    default: return { title, sub: time, missed: false };
  }
}

export interface Row { id: string; at: string; m?: Message; c?: LogCall }

/** Messages (in their own order) with the calls between them, by the time each call ended. With a full page of messages
 *  loaded, calls from before the first one are left out: what surrounds them is not on screen. */
export function timeline(list: Message[], calls: LogCall[], page = 50): Row[] {
  const t = (iso: string) => new Date(iso).getTime();
  const todo = calls.filter((c) => list.length < page || t(c.ended_at) >= t(list[0].created_at)).sort((a, b) => t(a.ended_at) - t(b.ended_at));
  const row = (c: LogCall): Row => ({ id: c.id, at: c.ended_at, c });
  const out: Row[] = [];
  for (const m of list) {
    while (todo.length && t(todo[0].ended_at) < t(m.created_at)) out.push(row(todo.shift()!));
    out.push({ id: m.id, at: m.created_at, m });
  }
  return [...out, ...todo.map(row)];
}

export const dayKey = (iso: string) => new Date(iso).toDateString();

/** Consecutive rows of the same day. start: index of the first one in the whole list. */
export function byDay(rows: Row[]): { key: string; start: number; rows: Row[] }[] {
  const out: { key: string; day: string; start: number; rows: Row[] }[] = [];
  rows.forEach((r, i) => {
    const day = dayKey(r.at), last = out.at(-1);
    if (last?.day === day) { last.rows.push(r); return; }
    // A wrong device clock can bring a day back; {#each} needs unique keys.
    const again = out.filter((d) => d.day === day).length;
    out.push({ key: again ? `${day}#${again}` : day, day, start: i, rows: [r] });
  });
  return out;
}
