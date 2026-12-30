// Panel Chat: EraChat yang digambar HR sendiri. Intinya (`#lib/erachat`) disalin dari EraChat, jangan diubah di sini.
// Peramban berbicara langsung dengan server EraChat; server HR tidak pernah memegang sesi atau isi chat.
import { ApiError, api } from '#lib/api';
import { accessToken, api as erachat, endOtherPanel, setPanelPass, setServer, usePanel } from '#lib/erachat/api';
import { getAccessToken } from '#lib/tokens';

// Panel yang pernah dibuka selama login HR ini, sama untuk semua tab. key = satu login HR: berganti berarti EraChat mengakhiri sesi panelnya.
const KEY = 'chatPanel';
export type ChatSession = { url: string; key: string; account: string };
const saved = (): ChatSession | null => { try { return JSON.parse(localStorage.getItem(KEY) ?? 'null'); } catch { return null; } };

// Tempat terakhir di tab ini, supaya muat ulang halaman tidak melempar pengguna ke daftar chat.
const PLACE = 'chatPlace';
/** Pesan teratas yang terlihat saat percakapan tidak sedang di paling bawah; top = jaraknya dari tepi atas. */
export type ChatSpot = { conv: string; id: string; seq: number; top: number };
export type ChatPlace = { account: string; open: boolean; active: string; drafts: Record<string, string>; spot: ChatSpot | null };
export function lastPlace(account: string): ChatPlace | null {
  try { const p = JSON.parse(sessionStorage.getItem(PLACE) ?? 'null'); return p?.account === account ? p : null; } catch { return null; }
}
export function keepPlace(p: ChatPlace): void { try { sessionStorage.setItem(PLACE, JSON.stringify(p)); } catch { /* muat ulang mulai dari daftar */ } }

export type ChatStatus = { enabled: boolean; linked: boolean; url?: string };
export const chat = $state({
  status: null as ChatStatus | null, // null = belum diketahui (server EraChat tidak menjawab)
  session: null as ChatSession | null, // terisi = chat hidup, juga saat panel ditutup
  open: false,
  unread: 0,
  drafts: {} as Record<string, string>, // tulisan yang belum dikirim, per percakapan
  spot: null as ChatSpot | null, // sedang membaca di mana
  area: null as { top: number; bottom: number; full: boolean } | null, // tempat panel di halaman yang tampil (ChatSlot)
  wide: false,
  canWiden: true,
  say: null as ((text: string, run: () => void) => void) | null, // pengganti pemberitahuan di layar, saat panel ini tampil di IAS
});

export async function loadChat(): Promise<void> {
  chat.status = await api<ChatStatus>('/api/v1/me/erachat');
}

/** Sudah tertaut = Chat langsung hidup (panel tertutup) selama masuk di HR. Akun tanpa data karyawan ditolak server: tombolnya tidak tampil. */
export async function syncChat(account: string): Promise<void> {
  try {
    await loadChat();
    if (chat.status?.linked && chat.status.url && !chat.session && getAccessToken()) startChat(chat.status.url, account);
  } catch (err) { if (err instanceof ApiError && err.status === 403) chat.status = { enabled: false, linked: false }; }
}

/** CSP di header server web sudah menyebut alamat yang boleh dihubungi. Tanpa itu, hanya CSP <meta> yang longgar yang berlaku. */
export function narrowed(csp: string | null): boolean {
  const to = /(?:^|[;,])\s*connect-src\s([^;,]*)/i.exec(csp ?? '')?.[1].trim().split(/\s+/);
  return !!to && !to.some((x) => /^(?:\*|https?:|wss?:)$/i.test(x));
}

/** Benar bila server web ini siap untuk Chat: header CSP yang lupa dipasang, atau hilang lagi, membuat Chat tidak menyala. */
export async function guarded(): Promise<boolean> {
  return import.meta.env.DEV || narrowed((await fetch('/', { method: 'HEAD', cache: 'no-store' })).headers.get('Content-Security-Policy'));
}

/** Panel dibuka: hidupkan chatnya. */
export function startChat(url: string, account: string): void {
  let s = saved();
  if (s?.account !== account || s.url !== url) s = { url, key: crypto.randomUUID(), account };
  localStorage.setItem(KEY, JSON.stringify(s));
  signIn();
  chat.session = s;
}

/** Karyawan yang sudah masuk di HR tidak perlu masuk lagi di Chat. */
const signIn = () => setPanelPass(async (key) => (await api<{ pass: string }>('/api/v1/me/erachat/panel', { method: 'POST', body: JSON.stringify({ key }) })).pass);

/** Setelah muat ulang atau di tab baru: chat yang pernah dibuka hidup lagi (panel tertutup), supaya angka belum dibaca dan panggilan tetap jalan. */
export async function resumeChat(account: string): Promise<void> {
  const s = saved();
  if (s?.account === account) { signIn(); if (chat.session?.key !== s.key) chat.session = s; } // sama = pindah antara portal dan HR: panelnya jangan dipasang dua kali
  else await drop(); // sisa akun lain yang sesi HR-nya habis tanpa keluar
}

export function closeChat(): void {
  chat.open = false;
  document.getElementById('chat-button')?.focus();
}

/** Keluar dari HR: sesi EraChat di panel ikut diakhiri di semua tab, supaya orang berikutnya di komputer yang sama tidak melihat chatnya. */
export function endChat(): Promise<void> {
  const done = drop(); // selagi token-nya masih ada: menutup panel di bawah ini melupakannya
  Object.assign(chat, { status: null, session: null, open: false, unread: 0, drafts: {}, spot: null });
  return done;
}

async function drop(): Promise<void> {
  try { sessionStorage.removeItem(PLACE); } catch { /* tidak ada */ }
  const s = saved();
  if (!s) return;
  localStorage.removeItem(KEY);
  setPanelPass(null); // jangan masuk lagi selagi keluar
  setServer(s.url);
  const end = async () => {
    if (accessToken()) await erachat('POST', '/auth/logout').catch(() => {});
    usePanel(crypto.randomUUID()); // key lain: server mengakhiri sesi yang tersisa di cookie
    await endOtherPanel();
  };
  await Promise.race([end().catch(() => {}), new Promise((done) => setTimeout(done, 4000))]); // EraChat mati = berhenti menunggu
}
