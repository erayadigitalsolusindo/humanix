// Tujuan setelah login dari ?next=: hanya path lokal. "//", "\" dan karakter kontrol ditolak karena
// browser bisa membacanya sebagai alamat situs lain. Tidak sah = '' (pakai tujuan bawaan).
export function safeNext(raw: string | null): string {
  return raw && /^\/(?!\/)[^\\\p{Cc}]*$/u.test(raw) ? raw : '';
}
