<script lang="ts">
  import { goto } from '$app/navigation';
  import { page } from '$app/state';
  import { ApiError } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import Icon from '#lib/Icon.svelte';
  import { API_BASE, consumeHashTokens, getAccessToken } from '#lib/tokens';

  let email = $state('');
  let password = $state('');
  let totp = $state('');
  let needTotp = $state(false);
  let showPass = $state(false);
  let error = $state('');
  let busy = $state(false);
  let ssoError = $derived(page.url.searchParams.get('sso_error'));

  const SSO_MESSAGES: Record<string, string> = {
    state: 'Sesi masuk Eraya SSO kedaluwarsa. Coba lagi.',
    denied: 'Masuk dengan Eraya SSO dibatalkan.',
    exchange: 'Gagal menukar kode Eraya SSO. Coba lagi.',
    token: 'Identitas dari Eraya SSO tidak valid.',
    email: 'Akun Eraya Anda tidak memiliki email.',
    disabled: 'Akun Anda dinonaktifkan. Hubungi admin HR.',
    unverified: 'Email akun HR Anda belum diverifikasi. Masuk dengan email + sandi, lalu verifikasi email di Profil sebelum memakai Eraya SSO.',
    server: 'Terjadi kesalahan saat masuk dengan Eraya SSO.'
  };

  $effect(() => {
    // Bila token sudah ada (mis. baru kembali dari SSO), langsung ke dasbor.
    if (consumeHashTokens() || getAccessToken()) {
      auth
        .init()
        .then(() => {
          if (auth.me) goto('/', { replaceState: true });
        })
        .catch(() => undefined);
    }
  });

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    error = '';
    busy = true;
    try {
      await auth.login(email, password, totp);
      await goto('/', { replaceState: true });
    } catch (err) {
      if (err instanceof ApiError && err.code === 'HR-AUTH-015') {
        needTotp = true; // akun ber-MFA: minta kode autentikator lalu kirim ulang
      }
      error = err instanceof ApiError ? err.message : 'Gagal masuk. Coba lagi.';
    } finally {
      busy = false;
    }
  }
</script>

<div class="grid min-h-screen lg:grid-cols-2">
  <!-- Panel merek -->
  <div class="relative hidden overflow-hidden bg-primary p-10 text-white lg:flex lg:flex-col lg:justify-between">
    <div class="absolute -top-24 -right-24 size-96 rounded-full bg-white/10"></div>
    <div class="absolute -bottom-32 -left-16 size-96 rounded-full bg-black/10"></div>
    <div class="relative flex items-center gap-3">
      <div class="grid size-10 place-items-center rounded-xl bg-white/15 text-lg font-black">E</div>
      <div>
        <p class="leading-tight font-bold">Eraya HR</p>
        <p class="text-xs text-white/70">HRIS · Absensi · Penggajian</p>
      </div>
    </div>
    <div class="relative max-w-md">
      <p class="text-3xl leading-tight font-extrabold">Kelola karyawan, kehadiran, dan gaji dalam satu tempat.</p>
      <p class="mt-4 text-sm leading-relaxed text-white/80">
        Terhubung ke Intelligent Accounting System (IAS). Presensi wajah berjalan lokal di perangkat, data tetap di kendali
        rumah sakit.
      </p>
    </div>
    <p class="relative text-xs text-white/60">© 2026 Eraya HR</p>
  </div>

  <!-- Form login -->
  <div class="flex items-center justify-center p-6 sm:p-10">
    <div class="w-full max-w-sm">
      <div class="mb-8 flex items-center gap-3 lg:hidden">
        <div class="grid size-9 place-items-center rounded-xl bg-primary font-black text-white">E</div>
        <p class="font-bold">Eraya HR</p>
      </div>

      <h1 class="text-2xl font-extrabold tracking-tight">Masuk ke akun Anda</h1>
      <p class="mt-1.5 text-sm text-muted">Gunakan akun HR atau Eraya SSO rumah sakit.</p>

      {#if ssoError}
        <p class="mt-4 rounded-xl border border-danger/40 bg-danger-soft px-4 py-3 text-sm text-danger">
          {SSO_MESSAGES[ssoError] ?? 'Gagal masuk dengan Eraya SSO. Coba lagi.'}
        </p>
      {/if}

      <form class="mt-7 space-y-4" onsubmit={submit}>
        <div>
          <label class="label" for="email">Email atau username</label>
          <input class="input" id="email" type="text" placeholder="admin@rscontoh.id" autocomplete="username" bind:value={email} required />
        </div>
        <div>
          <label class="label" for="password">Kata sandi</label>
          <div class="relative">
            <input
              class="input pr-11"
              id="password"
              type={showPass ? 'text' : 'password'}
              placeholder="••••••••••"
              autocomplete="current-password"
              bind:value={password}
              required
            />
            <button
              type="button"
              class="btn btn-ghost btn-icon absolute top-1/2 right-1 size-8 -translate-y-1/2"
              aria-label={showPass ? 'Sembunyikan sandi' : 'Lihat sandi'}
              onclick={() => (showPass = !showPass)}
            >
              <Icon name={showPass ? 'eyeOff' : 'eye'} />
            </button>
          </div>
        </div>

        {#if needTotp}
          <div>
            <label class="label" for="totp">Kode autentikator (6 digit)</label>
            <input class="input tracking-[0.3em]" id="totp" inputmode="numeric" autocomplete="one-time-code" maxlength="6" pattern="[0-9]{6}" bind:value={totp} required />
          </div>
        {/if}
        {#if error}
          <p class="rounded-xl border border-danger/40 bg-danger-soft px-3.5 py-2.5 text-sm text-danger">{error}</p>
        {/if}

        <button class="btn btn-primary w-full" type="submit" disabled={busy}>
          {busy ? 'Memproses…' : 'Masuk'}
        </button>
      </form>

      <div class="my-6 flex items-center gap-3 text-xs text-muted">
        <span class="h-px flex-1 bg-line"></span>atau<span class="h-px flex-1 bg-line"></span>
      </div>

      <a class="btn btn-outline w-full" href={`${API_BASE}/api/v1/auth/sso/start?redirect=/`}>
        <Icon name="shield" /> Masuk dengan Eraya SSO
      </a>

      <p class="mt-6 text-center text-xs leading-relaxed text-muted">
        Belum punya akun? Minta undangan email ke admin HR.
      </p>
    </div>
  </div>
</div>
