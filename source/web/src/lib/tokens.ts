// Penyimpanan token (localStorage) dan rotasi refresh token.
// Token akses hanya dipakai di sisi klien (SPA, ssr=false).

export const API_BASE: string =
  (import.meta.env.VITE_API_BASE_URL as string | undefined)?.replace(/\/$/, '') ?? ''; // kosong = same-origin (proxy Vite di dev)

const ACCESS_KEY = 'eraya_hr_access';
const REFRESH_KEY = 'eraya_hr_refresh';

function safeGet(key: string): string | null {
  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}

export function getAccessToken(): string | null {
  return safeGet(ACCESS_KEY);
}

export function getRefreshToken(): string | null {
  return safeGet(REFRESH_KEY);
}

export function saveTokens(pair: { access_token: string; refresh_token: string }): void {
  try {
    localStorage.setItem(ACCESS_KEY, pair.access_token);
    localStorage.setItem(REFRESH_KEY, pair.refresh_token);
  } catch {
    /* penyimpanan diblokir: sesi hanya bertahan di memori halaman */
  }
}

export function clearTokens(): void {
  try {
    localStorage.removeItem(ACCESS_KEY);
    localStorage.removeItem(REFRESH_KEY);
  } catch {
    /* abaikan */
  }
}

// Callback Eraya SSO mengarahkan browser ke web dengan token di fragmen URL (#access_token=...).
// Fungsi ini mengambil token dari fragmen lalu membersihkan URL.
export function consumeHashTokens(): boolean {
  if (typeof window === 'undefined') return false;
  const hash = window.location.hash;
  if (!hash || hash.length < 2) return false;
  const params = new URLSearchParams(hash.slice(1));
  const access = params.get('access_token');
  const refresh = params.get('refresh_token');
  if (!access || !refresh) return false;
  saveTokens({ access_token: access, refresh_token: refresh });
  history.replaceState(null, '', window.location.pathname + window.location.search);
  return true;
}

let refreshing: Promise<boolean> | null = null;

// Tiap jendela menu adalah iframe satu origin. Rotasi token hanya dijalankan induk: refresh token sekali pakai,
// jadi dua iframe yang merotasi bersamaan akan membuat sesi dicabut.
type Host = Window & { __hrRefresh?: () => Promise<boolean> };
export const embedded = typeof window !== 'undefined' && window.self !== window.top;
if (typeof window !== 'undefined' && !embedded) (window as Host).__hrRefresh = refreshTokens;

// Rotasi refresh token. Mengembalikan true bila token akses baru tersimpan.
export async function refreshTokens(): Promise<boolean> {
  if (embedded) {
    try {
      const host = (window.top as Host).__hrRefresh;
      if (host) return host();
    } catch {
      /* induk beda origin: rotasi sendiri */
    }
  }
  if (refreshing) return refreshing;
  refreshing = (async () => {
    const rt = getRefreshToken();
    if (!rt) return false;
    try {
      const res = await fetch(`${API_BASE}/api/v1/auth/refresh`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ refresh_token: rt })
      });
      if (!res.ok) {
        clearTokens();
        return false;
      }
      const data = (await res.json()) as { access_token: string; refresh_token: string };
      saveTokens(data);
      return true;
    } catch {
      return false;
    } finally {
      refreshing = null;
    }
  })();
  return refreshing;
}
