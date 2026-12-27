// COPIED from EraChat (web/src/lib) by web/scripts/share-core.ts. Change it there, not here.
import { api } from './api';

// Mirrors the server allow-list (internal/media/service.go). The server is the authority; this only
// gives a friendly error before uploading a large file that would be refused anyway.
export const ALLOWED = new Set([
  'image/jpeg', 'image/png', 'image/webp', 'image/gif', 'video/mp4', 'video/webm',
  'audio/mpeg', 'audio/ogg', 'audio/mp4', 'audio/webm', 'application/pdf',
]);
const INLINE = (mime: string) => mime.startsWith('image/') || mime.startsWith('video/') || mime.startsWith('audio/');
export const isInline = INLINE;

export function fmtSize(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(0)} KB`;
  return `${(n / 1024 / 1024).toFixed(1)} MB`;
}

export function checkFile(f: { type: string; size: number; name: string }): string | null {
  if (!f.size) return 'File kosong';
  if (!ALLOWED.has(f.type)) return `Tipe file tidak didukung (${f.type || 'tidak dikenal'})`;
  return null;
}

/** upload-url -> PUT with the returned headers -> complete. Returns the media id to attach to a message. */
export async function uploadFile(f: File): Promise<string> {
  const up = await api<{ media_id: string; upload_url: string; headers: Record<string, string> }>('POST', '/media/upload-url',
    { filename: f.name, mime_type: f.type, size_bytes: f.size });
  const put = await fetch(up.upload_url, { method: 'PUT', headers: up.headers, body: f });
  if (!put.ok) throw new Error('Unggah ke penyimpanan gagal');
  await api('POST', `/media/${up.media_id}/complete`);
  return up.media_id;
}

/** Download URLs live 60s: ask right before use (M14). */
export const downloadUrl = (id: string) => api<{ url: string }>('GET', `/media/${id}/download-url`).then((d) => d.url);
