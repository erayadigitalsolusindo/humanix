// Sesi web. Refresh token ada di cookie HttpOnly yang tidak bisa dibaca skrip (server: internal/auth/web_session.go);
// token akses hanya di memori halaman, jadi setiap halaman yang dimuat memintanya lewat refreshTokens().

export const API_BASE: string =
  (import.meta.env.VITE_API_BASE_URL as string | undefined)?.replace(/\/$/, '') ?? ''; // kosong = same-origin (proxy Vite di dev)

const PENDING = 'logoutPending'; // logout yang belum sampai ke server: '1' atau 'idle'
const OLD = ['eraya_hr_access', 'eraya_hr_refresh']; // versi lama menyimpan token di localStorage; hapus setelah 27 Januari 2027 (umur sesi 30 hari)

// Tiap jendela menu adalah iframe satu origin: token akses dan rotasinya milik halaman induk.
type Session = { access: string; refresh: () => Promise<boolean> };
type Host = Window & { __hrSession?: Session };
const inFrame = typeof window !== 'undefined' && window.self !== window.top;
const ours = (): boolean => { try { return !!window.top!.location.href; } catch { return false; } };
export const embedded = inFrame && ours();
/** Ditampilkan aplikasi lain (halaman /chat di IAS): sesinya sendiri, bukan milik halaman induk. */
export const framed = inFrame && !embedded;
// Halaman induk dari rilis sebelum ini (tab yang belum dimuat ulang) menyimpan sesinya di tempat lain. Muat ulang induknya sebelum
// refresh token-nya terpakai di sini; kalau tidak, induk kehilangan sesi dan kembali ke halaman masuk.
const outdated = embedded && !(window.top as Host).__hrSession;
if (outdated) window.top!.location.reload();
const session: Session = outdated ? { access: '', refresh: () => new Promise(() => {}) } : (embedded && (window.top as Host).__hrSession) || { access: '', refresh: () => (refreshing ??= exclusive(rotate).finally(() => (refreshing = null))) };
if (typeof window !== 'undefined' && !embedded) (window as Host).__hrSession = session;

export const getAccessToken = (): string => session.access;
export const setAccessToken = (token: string): void => { session.access = token; };
export const clearTokens = (): void => setAccessToken('');

/** Isi token akses: akun (sub), perusahaan aktif (cid), id sesi (sid). */
export const claims = (token: string): { sub: string; cid?: string; sid: string } => JSON.parse(atob(token.split('.')[1].replace(/-/g, '+').replace(/_/g, '/')));

let refreshing: Promise<boolean> | null = null;
let queue: Promise<unknown> = Promise.resolve();
/** Satu per satu di semua tab: refresh token sekali pakai, jadi permintaan yang mengganti cookie tidak boleh bersamaan. */
function exclusive<T>(run: () => Promise<T>): Promise<T> {
  if (navigator.locks) return navigator.locks.request('eraya-hr-session', run) as Promise<T>;
  const next = queue.then(run, run); // tanpa HTTPS peramban tidak punya kunci antar-tab
  queue = next.catch(() => undefined);
  return next;
}

// keepalive: cookie pengganti tetap diterima walau halaman ditutup saat itu juga. Batas waktu: satu tab yang macet tidak menahan tab lain.
const post = (path: string, body: object): Promise<Response | null> =>
  fetch(`${API_BASE}/api/v1/auth/${path}`, { method: 'POST', keepalive: true, headers: { 'Content-Type': 'application/json', 'X-Web-Session': '1' }, body: JSON.stringify(body), signal: AbortSignal.timeout(30_000) }).catch(() => null);

async function sendLogout(): Promise<boolean> {
  const why = localStorage.getItem(PENDING);
  if (!why) return true;
  const ok = !!(await post('logout', { idle: why === 'idle' }))?.ok;
  if (ok) localStorage.removeItem(PENDING);
  return ok;
}

async function rotate(): Promise<boolean> {
  if (!(await sendLogout())) return false; // sudah keluar: cookie yang tertinggal tidak boleh memasukkan orang lagi
  const before = session.access;
  const res = await post('refresh', { refresh_token: localStorage.getItem(OLD[1]) ?? '' });
  if (res?.ok || res?.status === 401) OLD.forEach((k) => localStorage.removeItem(k));
  if (!res?.ok) {
    if (res?.status === 401) clearTokens();
    return false;
  }
  const { access_token } = (await res.json()) as { access_token: string };
  if (before) {
    const a = claims(before), b = claims(access_token);
    if (a.sub !== b.sub || a.cid !== b.cid) { // tab lain sudah berganti akun atau perusahaan: tampilan ini milik yang lama
      location.reload();
      return new Promise(() => {});
    }
  }
  setAccessToken(access_token);
  return true;
}

/** Minta token akses baru dengan cookie sesi. false = belum masuk, atau server tidak terjangkau. */
export const refreshTokens = (): Promise<boolean> => session.refresh();

/** Jalankan login; cookie-nya menggantikan sesi sebelumnya di peramban ini. */
export const startSession = (login: () => Promise<{ access_token: string }>): Promise<void> =>
  exclusive(async () => {
    setAccessToken((await login()).access_token);
    localStorage.removeItem(PENDING);
  });

/** Akhiri sesi. Gagal (mis. koneksi putus) = diingat dan dikirim sebelum cookie itu dipakai lagi, karena skrip tidak bisa menghapusnya. */
export function endSession(idle: boolean): Promise<boolean> {
  localStorage.setItem(PENDING, idle ? 'idle' : '1');
  clearTokens();
  return exclusive(sendLogout);
}
