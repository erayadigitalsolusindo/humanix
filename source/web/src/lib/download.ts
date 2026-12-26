// Unduh berkas dari API memakai token sesi. Galat API dilempar dengan pesan servernya.
import { ApiError } from '#lib/api';
import { API_BASE, getAccessToken, refreshTokens } from '#lib/tokens';

export async function download(path: string, filename: string): Promise<void> {
  const get = () => fetch(`${API_BASE}${path}`, { headers: { Authorization: `Bearer ${getAccessToken() ?? ''}` } });
  let res = await get();
  if (res.status === 401 && (await refreshTokens())) res = await get();
  if (!res.ok) {
    const err = (await res.json().catch(() => null))?.error;
    throw new ApiError(res.status, err?.code ?? 'HR-INT-001', err?.message ?? 'Gagal mengunduh berkas.', err?.details);
  }
  save(await res.blob(), filename);
}

export function save(blob: Blob, filename: string): void {
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  a.click();
  URL.revokeObjectURL(url);
}
