// Tujuan setelah login dari ?next=: hanya path lokal. "//", "\" dan karakter kontrol ditolak karena
// browser bisa membacanya sebagai alamat situs lain. Tidak sah = '' (pakai tujuan bawaan).
export function safeNext(raw: string | null): string {
  return raw && /^\/(?!\/)[^\\\p{Cc}]*$/u.test(raw) ? raw : '';
}

// Alamat dari server EraChat, untuk dibuka di tab baru: hanya http(s), karena "javascript:" berjalan sebagai halaman HR. Tidak sah = ''.
export function webUrl(raw: string): string {
  return /^https?:\/\//i.test(raw) ? raw : '';
}
