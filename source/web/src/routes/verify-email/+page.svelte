<script lang="ts">
  import { onMount } from 'svelte';
  import ThemeButton from '#lib/ThemeButton.svelte';
  import { ApiError, api } from '#lib/api';
  import { appName, logo } from '#lib/brand.svelte.ts';

  // Tautan verifikasi email (HR-ORG-02): token di fragmen URL agar tidak terkirim ke log server.
  let status = $state<'busy' | 'ok' | 'error'>('busy');
  let message = $state('');

  onMount(async () => {
    const token = new URLSearchParams(location.hash.slice(1)).get('token') ?? '';
    history.replaceState(null, '', location.pathname);
    try {
      await api('/api/v1/auth/verify-email', { method: 'POST', body: JSON.stringify({ token }) }, { auth: false });
      status = 'ok';
    } catch (err) {
      status = 'error';
      message = err instanceof ApiError ? err.message : 'Gagal memverifikasi email.';
    }
  });
</script>

<header class="flex items-center justify-between border-b border-slate-200 bg-white px-6 py-3">
  <a href="/login" class="flex items-center gap-2"><img src={logo()} alt="" class="logo h-9 w-auto max-w-40 object-contain" /><span class="font-bold text-primary-900">{appName()}</span></a>
  <ThemeButton />
</header>
<main class="grid place-items-center p-6 pt-16">
  <div class="card card-pad w-full max-w-sm text-center">
    <p class="card-title">Verifikasi email</p>
    {#if status === 'busy'}
      <p class="mt-3 text-sm text-muted">Memverifikasi…</p>
    {:else if status === 'ok'}
      <p class="mt-3 text-sm text-success">Email Anda sudah terverifikasi.</p>
    {:else}
      <p class="mt-3 text-sm text-danger">{message}</p>
    {/if}
    <a class="btn btn-primary mt-5 w-full" href="/login">Ke halaman masuk</a>
  </div>
</main>
