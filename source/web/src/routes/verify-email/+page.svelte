<script lang="ts">
  import { onMount } from 'svelte';
  import { ApiError, api } from '#lib/api';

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

<div class="grid min-h-screen place-items-center p-6">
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
</div>
