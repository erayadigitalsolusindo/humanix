// COPIED from EraChat (web/src/lib) by web/scripts/share-core.ts. Change it there, not here.
// Small presentation helpers shared by the sidebar, chat header and info panel.
import type { VideoTrack } from 'livekit-client';
import type { Mode } from './types';

const palette = ['#E5173A', '#1970C8', '#0B7F48', '#A06000', '#8E44AD', '#4B5563', '#C2410C', '#007A7A']; // white initials sit on these: keep contrast >= 4.5 (ui.test.ts)

const graphemes = new Intl.Segmenter();
/** First visible character of a word; an emoji stays whole. */
const first = (w: string) => { for (const g of graphemes.segment(w)) return g.segment.toUpperCase(); return ''; };
export const initials = (s = '', words = 2) => s.trim().split(/\s+/).slice(0, words).map(first).join('') || '?';

/** Flat colour picked from the name, so a person keeps the same colour everywhere. */
export function avatarBg(seed = '') {
  return palette[[...seed].reduce((h, ch) => (h * 31 + ch.charCodeAt(0)) >>> 0, 7) % palette.length];
}

export const modeLabel: Record<Mode, string> = { online: 'Online', idle: 'Idle', dnd: 'Jangan ganggu', invisible: 'Tak terlihat' };
export const presenceLabel = (p?: { online?: boolean; status?: Mode }) => (p?.online ? modeLabel[p.status || 'online'] : 'Offline');

const letters = (s: string) => s.toLowerCase().replace(/[^\p{L}\p{N}]/gu, '');
/** Whether typed names the thing about to be deleted; emoji and punctuation are hard to type, so they do not count. */
export const namesIt = (typed: string | null, name: string) => !!typed && letters(typed) === letters(name);
/** Asks to type the name before something big is deleted (or HAPUS, for a name without letters). */
export function confirmName(msg: string, name: string) {
  const word = letters(name) ? name : 'HAPUS';
  return namesIt(prompt(`${msg}\n\nKetik “${word}” untuk melanjutkan.`), word);
}
/** What everyone loses; part of every such question. */
export const TRASH_NOTE = 'Pesan dan file milik semua orang di dalamnya ikut hilang. Selama 7 hari masih bisa dipulihkan dari Sampah, setelah itu dihapus permanen. Salinan di backup server tetap ada sampai backup itu dibuang.';

/** "6 hari lagi", rounded up. */
export function daysLeft(iso: string, now = Date.now()) {
  const d = Math.ceil((new Date(iso).getTime() - now) / 864e5);
  return d > 0 ? `${d} hari lagi` : 'segera dihapus';
}

/** Length of a running call: "04:07", "1:02:09". */
export function clock(ms: number) {
  const s = Math.max(0, Math.floor(ms / 1000)), two = (n: number) => String(n).padStart(2, '0');
  return (s >= 3600 ? `${Math.floor(s / 3600)}:` : '') + `${two(Math.floor(s / 60) % 60)}:${two(s % 60)}`;
}

/** Connection quality in words and bars, from the round trip time. */
export const quality = (rtt: number) => (rtt < 150 ? { bars: 3, label: 'Bagus' } : rtt < 350 ? { bars: 2, label: 'Cukup' } : { bars: 1, label: 'Lemah' });

const sameDay = (a: Date, b: Date) => a.toDateString() === b.toDateString();

/** List timestamp: "14:05" today, "Kemarin", weekday this week, otherwise "12/11/26". */
export function shortTime(iso: string) {
  const d = new Date(iso), now = new Date();
  if (sameDay(d, now)) return d.toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit' });
  const y = new Date(now); y.setDate(now.getDate() - 1);
  if (sameDay(d, y)) return 'Kemarin';
  if (now.getTime() - d.getTime() < 6 * 864e5) return d.toLocaleDateString('id-ID', { weekday: 'short' });
  return d.toLocaleDateString('id-ID', { day: '2-digit', month: '2-digit', year: '2-digit' });
}

/** "baru saja", "5 mnt lalu", "3 jam lalu", "2 hari lalu". */
export function ago(iso: string | null | undefined, now = Date.now()) {
  if (!iso) return '';
  const s = Math.max(0, (now - new Date(iso).getTime()) / 1000);
  if (s < 60) return 'baru saja';
  if (s < 3600) return `${Math.floor(s / 60)} mnt lalu`;
  if (s < 86400) return `${Math.floor(s / 3600)} jam lalu`;
  return `${Math.floor(s / 86400)} hari lalu`;
}

/** Svelte action: shows a LiveKit track. Through the SDK, so that it knows the picture is on screen: it stops the download of what is not. */
export function track(node: HTMLVideoElement, t: VideoTrack) {
  t.attach(node);
  return { update: (n: VideoTrack) => { if (n !== t) { t.detach(node); (t = n).attach(node); } }, destroy: () => void t.detach(node) };
}

/** Svelte action: shows a stream or a single track in a media element. */
export function stream(node: HTMLMediaElement, s: MediaStream | MediaStreamTrack | null) {
  const set = (v: typeof s) => { node.srcObject = v instanceof MediaStreamTrack ? new MediaStream([v]) : v; };
  set(s);
  return { update: set, destroy: () => (node.srcObject = null) };
}
