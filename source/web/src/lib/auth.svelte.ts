// State autentikasi (Svelte 5 runes) untuk seluruh halaman.
import { api } from './api';
import { clearTokens, getAccessToken, getRefreshToken, refreshTokens, saveTokens } from './tokens';

export type Account = { id: string; name: string; email: string };

export type Me = {
  account: Account;
  company_id: string | null;
  role: string; // kunci peran
  role_label: string; // nama tampilan
  permissions: string[];
  apps?: string[]; // akses aplikasi di perusahaan aktif: hr, ias
  ias_enabled?: boolean; // false = HR berjalan tanpa IAS
  ias_web_url?: string; // kosong = belum diatur di server
  ias_sso?: boolean; // server OIDC HR aktif: IAS dibuka tanpa login ulang
  companies?: { id: string; name: string; code?: string }[];
  security?: { email_verified: boolean; mfa_enabled: boolean; has_password: boolean };
};

export type Company = {
  id: string;
  organization_id?: string;
  name: string;
  legal_name?: string;
  npwp?: string;
  timezone?: string;
  created_at?: string;
  code?: string;
  can_edit?: boolean;
  ias_linked?: boolean;
  ias_sync_pending?: boolean; // belum sampai ke IAS; alasannya di ias_sync_error
  ias_sync_error?: string;
};

/** Nama perusahaan di pemilih, sama dengan IAS: "[KODE] Nama". */
export const companyLabel = (c: Company): string => (c.code ? `[${c.code}] ` : '') + c.name;

type LoginResponse = {
  access_token: string;
  refresh_token: string;
  token_type: string;
  expires_in: number;
  account: Account;
  company_id: string | null;
};

class AuthState {
  me = $state<Me | null>(null);
  companies = $state<Company[]>([]);
  canCreateCompany = $state(false); // pemilik organisasi
  iasAvailable = $state(false); // server bisa membuat perusahaan di IAS
  busy = $state(false);

  get activeCompany(): Company | null {
    if (!this.me?.company_id) return null;
    return this.companies.find((c) => c.id === this.me?.company_id) ?? null;
  }

  can(module: string, action: string): boolean {
    return this.me?.permissions.includes(`${module}:${action}`) ?? false;
  }

  // Boleh membuka aplikasi HR di web. Akun tanpa perusahaan tetap masuk kerangka HR seperti semula.
  get hr(): boolean {
    if (!this.me) return false;
    return !this.me.company_id || ((this.me.apps ?? ['hr']).includes('hr') && this.can('web', 'view'));
  }

  // Instalasi ini memakai IAS. Semua yang menyebut IAS di web wajib bersyarat ini, karena HR juga dijual tanpa IAS.
  get iasOn(): boolean {
    return this.me?.ias_enabled ?? false;
  }

  get ias(): boolean {
    return this.iasOn && (this.me?.apps?.includes('ias') ?? false);
  }

  // Tujuan setelah login: hanya HR → dasbor, selain itu portal.
  get home(): '/' | '/portal' {
    return this.hr && !this.ias ? '/' : '/portal';
  }

  // Muat ulang profil dari token yang tersimpan (atau coba refresh bila akses habis).
  async init(): Promise<void> {
    if (!getAccessToken()) await refreshTokens();
    if (!getAccessToken()) {
      this.me = null;
      this.companies = [];
      return;
    }
    try {
      await this.load();
    } catch {
      clearTokens();
      this.me = null;
      this.companies = [];
    }
  }

  async load(): Promise<void> {
    const me = await api<Me>('/api/v1/auth/me');
    this.me = me;
    // Tanpa akses HR, /companies ditolak server; daftar ringkas dari /auth/me cukup untuk portal.
    if (!this.hr) {
      this.companies = me.companies ?? [];
      return;
    }
    const r = await api<{ items: Company[]; can_create: boolean; ias_available: boolean }>('/api/v1/companies');
    this.companies = r.items;
    this.canCreateCompany = r.can_create;
    this.iasAvailable = r.ias_available;
  }

  async login(email: string, password: string, totp = ''): Promise<void> {
    const pair = await api<LoginResponse>(
      '/api/v1/auth/login',
      { method: 'POST', body: JSON.stringify({ email, password, totp }) },
      { auth: false }
    );
    saveTokens(pair);
    await this.load();
  }

  async switchCompany(companyId: string): Promise<void> {
    const res = await api<{ access_token: string }>('/api/v1/auth/switch-company', {
      method: 'POST',
      body: JSON.stringify({ company_id: companyId })
    });
    saveTokens({ access_token: res.access_token, refresh_token: getRefreshToken() ?? '' });
  }

  async logout(): Promise<void> {
    const rt = getRefreshToken();
    if (rt) {
      await api(
        '/api/v1/auth/logout',
        { method: 'POST', body: JSON.stringify({ refresh_token: rt }) },
        { auth: false }
      ).catch(() => undefined);
    }
    clearTokens();
    this.me = null;
    this.companies = [];
  }
}

export const auth = new AuthState();
