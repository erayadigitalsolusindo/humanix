// COPIED from EraChat (web/src/lib) by web/scripts/share-core.ts. Change it there, not here.
// What a notice on this device shows. Kept per device: a laptop on a counter needs another choice than a phone in a pocket.
// Which messages give a notice at all is User.notify_level, because the server needs that for Web Push.
export type Detail = 'full' | 'name' | 'hidden';
const KEY = 'erachat.notify';
const load = (): { detail?: Detail; sound?: boolean } => { try { return JSON.parse(localStorage.getItem(KEY) ?? '{}') ?? {}; } catch { return {}; } };

class Notify {
  detail = $state<Detail>(load().detail ?? 'full');
  sound = $state(load().sound ?? true);
  set(change: { detail?: Detail; sound?: boolean }) {
    Object.assign(this, change);
    try { localStorage.setItem(KEY, JSON.stringify({ detail: this.detail, sound: this.sound })); } catch { /* only lasts until the page is closed */ }
  }
}
export const notify = new Notify();

/** The words of a notice. shared: a chat with more people, so the sender is not in its name. */
export function notice(detail: Detail, n: { chat: string; who: string; text: string; shared: boolean; tagged: boolean }) {
  if (detail === 'hidden') return { title: 'Erachat', body: n.tagged ? 'Anda ditandai' : 'Pesan baru' };
  const what = n.tagged ? (n.shared ? `${n.who} menandai Anda` : 'Menandai Anda') : n.shared ? n.who : '';
  if (detail === 'name') return { title: n.chat, body: n.tagged ? what : n.shared ? `${n.who} mengirim pesan` : 'Pesan baru' };
  return { title: n.chat, body: what ? `${what}: ${n.text}` : n.text };
}
