// State autentikasi (Svelte 5 runes) untuk seluruh halaman.
import { api } from './api';
import { clearTokens, getAccessToken, getRefreshToken, refreshTokens, saveTokens } from './tokens';

export type Account = { id: string; name: string; email: string };

export type Me = {
  account: Account;
  company_id: string | null;
  role: string;
  permissions: string[];
  security?: { email_verified: boolean; mfa_enabled: boolean; has_password: boolean };
};

export type Company = {
  id: string;
  organization_id: string;
  name: string;
  legal_name?: string;
  npwp?: string;
  timezone: string;
  created_at: string;
};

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
  busy = $state(false);

  get activeCompany(): Company | null {
    if (!this.me?.company_id) return null;
    return this.companies.find((c) => c.id === this.me?.company_id) ?? null;
  }

  can(module: string, action: string): boolean {
    return this.me?.permissions.includes(`${module}:${action}`) ?? false;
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
    const companies = await api<{ items: Company[] }>('/api/v1/companies');
    this.me = me;
    this.companies = companies.items;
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
