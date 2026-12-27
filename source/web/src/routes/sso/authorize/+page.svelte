<script lang="ts">
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import { ApiError, api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import { idleLeft } from '#lib/idle.ts';
  import { appName, logo } from '#lib/brand.svelte.ts';
  import BrandName from '#lib/BrandName.svelte';
  import ThemeButton from '#lib/ThemeButton.svelte';
  import { endSession } from '#lib/tokens';

  // authorization_endpoint OIDC: IAS mengarahkan browser ke sini, API memutuskan, lalu browser kembali ke IAS membawa kode.
  const PARAMS = ['client_id', 'redirect_uri', 'response_type', 'scope', 'state', 'nonce', 'code_challenge', 'code_challenge_method'];
  let error = $state('');
  let unverified = $state(false);
  let sent = $state('');
  let busy = $state(false);

  const toLogin = () => goto(`/login?next=${encodeURIComponent(location.pathname + location.search)}`, { replaceState: true });

  onMount(async () => {
    await auth.init();
    if (!auth.me) return toLogin();
    // Kunci layar HR tidak boleh dilewati dengan membuka IAS: tunggu PIN (SessionGuard menampilkan layarnya).
    while (auth.me && (auth.locked || !idleLeft())) await new Promise((r) => setTimeout(r, 200));
    if (!auth.me) return; // keluar dari layar kunci
    const q = new URLSearchParams(location.search);
    try {
      const body = JSON.stringify(Object.fromEntries(PARAMS.map((k) => [k, q.get(k) ?? ''])));
      const res = await api<{ redirect_to: string }>('/api/v1/auth/oidc/authorize', { method: 'POST', body });
      location.replace(res.redirect_to);
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        await endSession(true); // sesi sudah dicabut: halaman login tidak boleh langsung mengarahkan balik ke sini
        return toLogin();
      }
      unverified = err instanceof ApiError && err.code === 'HR-AUTH-028';
      error = err instanceof ApiError ? err.message : 'Gagal membuka IAS. Coba lagi.';
    }
  });

  async function sendLink() {
    busy = true;
    try {
      await api('/api/v1/auth/verify-email/send', { method: 'POST' });
      sent = `Tautan verifikasi dikirim ke ${auth.me?.account.email}. Setelah email terverifikasi, buka IAS lagi.`;
    } catch (err) {
      sent = err instanceof ApiError ? err.message : 'Gagal mengirim tautan verifikasi.';
    } finally {
      busy = false;
    }
  }
</script>

<svelte:head><title>{['Masuk ke IAS', appName()].filter(Boolean).join(' · ')}</title></svelte:head>

<header class="flex items-center justify-between border-b border-slate-200 bg-white px-6 py-3">
  <span class="flex items-center gap-2"><img src={logo()} alt="" class="logo h-9 w-auto max-w-40 object-contain" /><BrandName /></span>
  <ThemeButton />
</header>
<main class="grid place-items-center p-6 pt-16">
  <div class="card card-pad w-full max-w-sm text-center">
    <h1 class="card-title">Masuk ke IAS</h1>
    {#if error}
      <p class="mt-3 text-sm text-danger" role="alert">{error}</p>
      {#if unverified}
        <button class="btn btn-outline mt-5 w-full" disabled={busy} onclick={sendLink}>Kirim tautan verifikasi</button>
        <p class="mt-3 text-sm text-muted" role="status">{sent}</p>
      {/if}
      <a class="btn btn-primary mt-5 w-full" href="/portal">Ke portal</a>
    {:else}
      <p class="mt-3 text-sm text-muted" role="status">Menghubungkan ke IAS…</p>
    {/if}
  </div>
</main>
