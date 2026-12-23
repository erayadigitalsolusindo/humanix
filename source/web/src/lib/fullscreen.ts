type Kb = { lock?: (k: string[]) => Promise<void>; unlock?: () => void };
const kb = () => (navigator as unknown as { keyboard?: Kb }).keyboard;

// Kunci Esc (Chrome/Edge) di Windows memasang hook keyboard tingkat rendah: tiap ketukan menunggu thread UI peramban,
// jadi ketikan tersendat. Maka kunci hanya saat tidak mengetik; fokus di kolom isian atau jendela (iframe) melepasnya.
function syncLock() {
	const a = document.activeElement as HTMLElement | null;
	const typing = !document.hasFocus() || !!a?.closest('input, textarea, select, iframe, [contenteditable]');
	if (document.fullscreenElement && !typing) kb()?.lock?.(['Escape']).catch(() => {});
	else kb()?.unlock?.();
}
let watching = false;
function watch() {
	if (watching) return;
	watching = true;
	const later = () => setTimeout(syncLock); // tunggu fokus selesai berpindah
	for (const e of ['focusin', 'focusout', 'fullscreenchange']) document.addEventListener(e, later);
	for (const e of ['focus', 'blur']) window.addEventListener(e, later);
}

/** Masuk layar penuh. Harus dipanggil dari aksi pengguna; penolakan peramban diabaikan. */
export async function enterFull() {
	sessionStorage.setItem('fsHint', '1');
	try {
		await document.documentElement.requestFullscreen();
		// Selama terkunci, Esc diteruskan ke halaman, jadi konfirmasi keluar bisa ditampilkan (tahan Esc tetap keluar paksa).
		watch();
		syncLock();
	} catch {
		/* ditolak peramban: tetap di mode biasa */
	}
}
