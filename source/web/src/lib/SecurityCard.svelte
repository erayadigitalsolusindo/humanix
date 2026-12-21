<script lang="ts">
  import { ApiError, api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';

  // HR-ORG-02: verifikasi email akun dan MFA TOTP (aplikasi autentikator) di halaman profil.
  let busy = $state(false);
  let error = $state('');
  let notice = $state('');
  let setup = $state<{ secret: string; otpauth_url: string; qr_code: string } | null>(null);
  let code = $state('');
  const sec = $derived(auth.me?.security);

  async function run(fn: () => Promise<void>) {
    busy = true;
    error = '';
    notice = '';
    try {
      await fn();
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal menghubungi server.';
    } finally {
      busy = false;
    }
  }

  const sendVerify = () =>
    run(async () => {
      await api('/api/v1/auth/verify-email/send', { method: 'POST' });
      notice = 'Tautan verifikasi dikirim ke email Anda (berlaku 24 jam).';
    });
  const startMFA = () =>
    run(async () => {
      setup = await api<{ secret: string; otpauth_url: string; qr_code: string }>('/api/v1/auth/mfa/setup', { method: 'POST' });
      code = '';
    });
  const toggleMFA = (enable: boolean) =>
    run(async () => {
      await api(`/api/v1/auth/mfa/${enable ? 'enable' : 'disable'}`, { method: 'POST', body: JSON.stringify({ code }) });
      setup = null;
      code = '';
      await auth.load();
      notice = enable ? 'MFA aktif. Login berikutnya meminta kode autentikator.' : 'MFA dimatikan.';
    });
</script>

<div class="card card-pad mt-6">
  <p class="card-title">Keamanan akun</p>
  {#if error}<p class="mt-2 text-sm text-danger">{error}</p>{/if}
  {#if notice}<p class="mt-2 text-sm text-primary">{notice}</p>{/if}
  <div class="mt-4 flex flex-wrap items-center gap-3 text-sm">
    <span class="font-semibold">Email</span>
    {#if sec?.email_verified}
      <span class="badge badge-success">Terverifikasi</span>
    {:else}
      <span class="badge badge-warning">Belum diverifikasi</span>
      <button class="btn btn-outline btn-sm" onclick={sendVerify} disabled={busy}>Kirim tautan verifikasi</button>
    {/if}
  </div>
  {#if sec?.has_password}
    <div class="mt-4 text-sm">
      <div class="flex flex-wrap items-center gap-3">
        <span class="font-semibold">MFA (aplikasi autentikator)</span>
        {#if sec.mfa_enabled}<span class="badge badge-success">Aktif</span>{:else}<span class="badge badge-neutral">Nonaktif</span>{/if}
        {#if !sec.mfa_enabled && !setup}<button class="btn btn-outline btn-sm" onclick={startMFA} disabled={busy}>Aktifkan MFA</button>{/if}
      </div>
      {#if setup}
        <p class="mt-3 text-muted">
          Pindai kode QR dengan Google Authenticator / Microsoft Authenticator / Aegis, atau masukkan kunci berikut secara manual.
        </p>
        {#if setup.qr_code}<img src={setup.qr_code} alt="Kode QR MFA" class="mt-2 size-44 rounded border border-line bg-white p-1" />{/if}
        <p class="mt-2 font-mono text-base tracking-wider select-all">{setup.secret}</p>
        <a class="text-xs text-primary underline" href={setup.otpauth_url}>Buka di aplikasi autentikator</a>
      {/if}
      {#if setup || sec.mfa_enabled}
        <form class="mt-3 flex flex-wrap items-end gap-2" onsubmit={(e) => { e.preventDefault(); toggleMFA(!sec.mfa_enabled); }}>
          <div>
            <label class="label" for="mfa-code">Kode 6 digit</label>
            <input class="input max-w-40 tracking-[0.3em]" id="mfa-code" inputmode="numeric" autocomplete="one-time-code" maxlength="6" pattern="[0-9]{6}" bind:value={code} required />
          </div>
          <button class="btn {sec.mfa_enabled ? 'btn-danger' : 'btn-primary'}" disabled={busy}>{sec.mfa_enabled ? 'Matikan MFA' : 'Konfirmasi & aktifkan'}</button>
        </form>
      {/if}
    </div>
  {/if}
</div>
