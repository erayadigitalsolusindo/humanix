// Batas waktu tanpa aktivitas (lamanya diatur tiap akun di Profil). Batas dan waktu aktivitas terakhir disimpan di localStorage supaya semua jendela (iframe) dan tab berbagi satu hitungan.
// shortcut: hanya ditegakkan di peramban; refresh token server tetap berlaku sampai masa habisnya. Tegakkan juga di /api/v1/auth/refresh bila kebijakan keamanan mewajibkan.
const KEY = 'lastActive', LIMIT = 'idleMinutes';

/** Sisa detik sebelum sesi habis. Belum ada catatan (0) = hitungan baru dimulai. */
export const secondsLeft = (last: number, now: number, limit: number) => (last ? Math.min(Math.max(Math.ceil((last - now) / 1000 + limit), 0), limit) : limit);
export const mmss = (s: number) => `${String(Math.floor(s / 60)).padStart(2, '0')}:${String(s % 60).padStart(2, '0')}`;

export const setIdleMinutes = (m: number) => localStorage.setItem(LIMIT, String(m));
export const resetIdle = () => localStorage.setItem(KEY, String(Date.now()));
export const clearIdle = () => localStorage.removeItem(KEY);

type Who = { id: string; has_pin: boolean; idle_action: 'lock' | 'logout' };
/**
 * Catatan sesi sebelumnya di peramban ini (last = "akun sesi") yang harus dibuang saat sesi baru dimuat. Login SSO kembali lewat muat ulang,
 * jadi dikenali dari id sesi. Akun yang sama dengan PIN tetap terkunci supaya kunci layar tidak bisa dilewati dengan masuk ulang lewat SSO.
 */
export function staleMarks(last: string, who: Who, session: string) {
	const [account, prev] = last.split(' ');
	const other = !!account && account !== who.id;
	return { idle: other || (prev !== session && !(who.has_pin && who.idle_action === 'lock')), locked: other || !who.has_pin };
}
export function startSession(who: Who, token: string) {
	const session: string = JSON.parse(atob(token.split('.')[1].replace(/-/g, '+').replace(/_/g, '/'))).sid;
	const stale = staleMarks(localStorage.getItem('idleSession') ?? '', who, session);
	if (stale.idle) clearIdle();
	if (stale.locked) localStorage.removeItem('locked');
	localStorage.setItem('idleSession', `${who.id} ${session}`);
}
export function idleLeft() {
	const last = Number(localStorage.getItem(KEY));
	if (!last) resetIdle();
	return secondsLeft(last, Date.now(), (Number(localStorage.getItem(LIMIT)) || 15) * 60);
}

let wrote = 0;
/** Dipanggil tiap ada aktivitas. Sesi yang sudah habis tidak hidup lagi hanya karena mouse bergerak (mis. laptop baru bangun). */
export function touchIdle() {
	const now = Date.now();
	if (Math.abs(now - wrote) < 1000 || !idleLeft()) return;
	wrote = now;
	resetIdle();
}
