// Whitelabel, konsep sama dengan IAS: satu merek untuk seluruh instalasi, isian kosong = tampilan bawaan. Disimpan di peramban
// supaya langsung tampil saat dimuat; jendela (iframe) hanya membaca simpanan itu dan ikut berganti lewat event storage.
import { api } from '#lib/api';
import { API_BASE } from '#lib/tokens';

export type Brand = {
  name: string; color: string; headline: string; tagline: string; login_style: string; logo: string; favicon: string; login_bg: string;
  hide_sso: boolean; hide_docs: boolean; whatsapp: string; email: string; terms_url: string; privacy_url: string;
};
export const brand = $state<Brand>({ name: '', color: '', headline: '', tagline: '', login_style: '', logo: '', favicon: '', login_bg: '', hide_sso: false, hide_docs: false, whatsapp: '', email: '', terms_url: '', privacy_url: '' });

export const DEFAULT_LOGO = '/logo.svg';
/** Judul tab peramban saat tidak ada modul yang dibuka. */
export const IDLE_TITLE = 'Human Management & Intelligence Experience';
/** Nama aplikasi satu baris untuk judul tab dan teks; '' bila dikosongkan di Whitelabel. Yang terlihat memakai BrandName.svelte (boleh dua baris). */
export const appName = () => brand.name.replace(/\s+/g, ' ');
export const logo = () => brand.logo || DEFAULT_LOGO;

function apply(b: Brand) {
  Object.assign(brand, b);
  document.documentElement.toggleAttribute('data-brand', !!brand.color); // skala warnanya di app.css
  document.documentElement.style.setProperty('--brand', brand.color);
  // Satu elemen ikon dari app.html yang diganti: dua <link rel="icon"> membuat peramban memilih sendiri.
  document.querySelector('link[rel=icon]')?.setAttribute('href', brand.favicon || '/favicon.svg');
}

/** true bila peramban ini sudah pernah menyimpan merek. */
export function applyCachedBrand(): boolean {
  try {
    const b = JSON.parse(localStorage.getItem('brand') ?? 'null');
    if (b) apply(b);
    return !!b;
  } catch {
    return false;
  }
}

/** Ambil merek dari server; gagal = pakai simpanan atau bawaan. */
export async function loadBrand(): Promise<void> {
  try {
    const b = await api<Brand>('/api/v1/brand', {}, { auth: false });
    for (const k of ['logo', 'favicon', 'login_bg'] as const) if (b[k]) b[k] = API_BASE + b[k];
    apply(b);
    localStorage.setItem('brand', JSON.stringify(b));
  } catch { /* lihat di atas */ }
}

/** Gambar apa pun (termasuk SVG) digambar ulang jadi PNG atau JPEG base64 di dalam kotak w×h; square = kanvas selalu penuh w×h. */
export async function toImage(file: Blob, w: number, h: number, type: 'png' | 'jpeg' = 'png', square = false): Promise<string> {
  const url = URL.createObjectURL(file);
  try {
    const img = new Image();
    img.src = url;
    await img.decode();
    const k = Math.min(1, w / img.naturalWidth, h / img.naturalHeight), iw = Math.max(1, Math.round(img.naturalWidth * k)), ih = Math.max(1, Math.round(img.naturalHeight * k));
    const c = document.createElement('canvas');
    c.width = square ? w : iw; c.height = square ? h : ih;
    const g = c.getContext('2d')!;
    if (type === 'jpeg') { g.fillStyle = '#fff'; g.fillRect(0, 0, c.width, c.height); } // JPEG tidak punya alfa
    g.imageSmoothingQuality = 'high';
    g.drawImage(img, (c.width - iw) / 2, (c.height - ih) / 2, iw, ih);
    return c.toDataURL(`image/${type}`, 0.82).split(',')[1];
  } finally {
    URL.revokeObjectURL(url);
  }
}
