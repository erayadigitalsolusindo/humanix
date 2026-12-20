// Klien HTTP tunggal untuk web. Semua panggilan API lewat sini, bukan fetch langsung di komponen.
import { API_BASE, clearTokens, getAccessToken, refreshTokens } from './tokens';

export class ApiError extends Error {
  status: number;
  code: string;
  details?: Record<string, unknown>;

  constructor(status: number, code: string, message: string, details?: Record<string, unknown>) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.details = details;
  }
}

function parseError(status: number, body: unknown): ApiError {
  const err = (body as { error?: { code?: string; message?: string; details?: Record<string, unknown> } })?.error;
  return new ApiError(
    status,
    err?.code ?? 'HR-INT-001',
    err?.message ?? 'Terjadi kesalahan pada server.',
    err?.details
  );
}

export async function api<T>(
  path: string,
  init: RequestInit = {},
  opts: { auth?: boolean } = {}
): Promise<T> {
  const useAuth = opts.auth !== false;
  const buildHeaders = () => {
    const headers = new Headers(init.headers);
    if (init.body && !headers.has('Content-Type')) headers.set('Content-Type', 'application/json');
    if (useAuth) {
      const token = getAccessToken();
      if (token) headers.set('Authorization', `Bearer ${token}`);
    }
    return headers;
  };

  let res: Response;
  try {
    res = await fetch(`${API_BASE}${path}`, { ...init, headers: buildHeaders() });
    if (res.status === 401 && useAuth) {
      const ok = await refreshTokens();
      if (ok) res = await fetch(`${API_BASE}${path}`, { ...init, headers: buildHeaders() });
      else clearTokens();
    }
  } catch {
    throw new ApiError(0, 'HR-NET-001', 'Tidak dapat terhubung ke server. Periksa koneksi dan alamat API.');
  }

  const text = await res.text();
  let body: unknown = null;
  if (text) {
    try {
      body = JSON.parse(text);
    } catch {
      body = null;
    }
  }
  if (!res.ok) throw parseError(res.status, body);
  return body as T;
}
