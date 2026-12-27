// Panel Chat: web EraChat dalam iframe (sisi EraChat: web/src/lib/panel.svelte.ts). Pengguna login EraChat di dalam panel;
// HR tidak pernah memegang sesi atau isi chat. Pesan antar-jendela hanya diterima dari dan dikirim ke origin EraChat.
import { api } from '#lib/api';

// Panel yang pernah dibuka selama login HR ini, sama untuk semua tab. key = satu login HR: berganti berarti EraChat mengakhiri sesi panelnya.
const KEY = 'chatPanel';
type Saved = { url: string; key: string; account: string };
const saved = (): Saved | null => { try { return JSON.parse(localStorage.getItem(KEY) ?? 'null'); } catch { return null; } };

export type ChatStatus = { enabled: boolean; linked: boolean; url?: string };
export const chat = $state({
  status: null as ChatStatus | null, // null = belum diketahui (server EraChat tidak menjawab)
  src: '', // terisi = iframe hidup, juga saat panel ditutup
  open: false,
  unread: 0,
});

export const panelSrc = (url: string, key: string) => `${url}/#panel=${key}`;

type FromChat = { type: 'active' } | { type: 'close' } | { type: 'state'; unread: number; ringing: boolean };
/** Pesan yang benar-benar berasal dari iframe EraChat itu; selain itu null. */
export function fromChat(e: Pick<MessageEvent, 'origin' | 'source' | 'data'>, frame: Window | null | undefined, src: string): FromChat | null {
  const d = e.data as { erachat?: unknown; unread?: unknown; ringing?: unknown } | null;
  if (!frame || e.source !== frame || e.origin !== new URL(src).origin) return null;
  if (d?.erachat === 'active' || d?.erachat === 'close') return { type: d.erachat };
  return d?.erachat === 'state' ? { type: 'state', unread: Number(d.unread) || 0, ringing: d.ringing === true } : null;
}

export async function loadChat(): Promise<void> {
  chat.status = await api<ChatStatus>('/api/v1/me/erachat');
}

/** Panel dibuka: hidupkan iframe-nya. */
export function startChat(url: string, account: string): void {
  let s = saved();
  if (s?.account !== account || s.url !== url) s = { url, key: crypto.randomUUID(), account };
  localStorage.setItem(KEY, JSON.stringify(s));
  chat.src = panelSrc(s.url, s.key);
}

/** Setelah muat ulang atau di tab baru: panel yang pernah dibuka hidup lagi (tertutup), supaya angka belum dibaca dan panggilan tetap jalan. */
export function resumeChat(account: string): void {
  const s = saved();
  if (s?.account === account) chat.src = panelSrc(s.url, s.key);
  else void drop(); // sisa akun lain yang sesi HR-nya habis tanpa keluar
}

/** Keluar dari HR: sesi EraChat di panel ikut diakhiri di semua tab, supaya orang berikutnya di komputer yang sama tidak melihat chatnya. */
export function endChat(): Promise<void> {
  Object.assign(chat, { status: null, src: '', open: false, unread: 0 });
  return drop();
}

async function drop(): Promise<void> {
  const s = saved();
  if (!s) return;
  localStorage.removeItem(KEY);
  // Iframe baru dengan key baru; berlaku juga di halaman tanpa panel (mis. /portal). EraChat mati = berhenti menunggu.
  const f = document.createElement('iframe'), src = panelSrc(s.url, crypto.randomUUID());
  f.hidden = true;
  f.src = src;
  await new Promise<void>((done) => {
    const got = (e: MessageEvent) => { if (fromChat(e, f.contentWindow, src)) end(); };
    const timer = setTimeout(() => end(), 4000);
    const end = () => { clearTimeout(timer); removeEventListener('message', got); f.remove(); done(); };
    addEventListener('message', got);
    f.onload = () => f.contentWindow?.postMessage({ erachat: 'panel' }, new URL(src).origin);
    document.body.append(f);
  });
}
