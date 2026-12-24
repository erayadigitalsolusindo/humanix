<script lang="ts">
  import { onMount } from 'svelte';
  import BrandName from '#lib/BrandName.svelte';
  import ThemeButton from '#lib/ThemeButton.svelte';
  import { ApiError, api } from '#lib/api';
  import { appName, logo } from '#lib/brand.svelte.ts';

  // Terima undangan anggota (HR-ORG-05) tanpa login.
  type Info = { company_name: string; email: string; role: string; account_exists: boolean };
  let token = '';
  let info = $state<Info | null>(null);
  let name = $state('');
  let password = $state('');
  let error = $state('');
  let busy = $state(false);
  let done = $state(false);

  onMount(async () => {
    token = new URLSearchParams(location.hash.slice(1)).get('token') ?? '';
    try {
      info = await api<Info>('/api/v1/invitations/lookup', { method: 'POST', body: JSON.stringify({ token }) }, { auth: false });
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Undangan tidak dapat dibuka.';
    }
  });

  async function accept(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    error = '';
    try {
      await api('/api/v1/invitations/accept', { method: 'POST', body: JSON.stringify({ token, name, password }) }, { auth: false });
      done = true;
      history.replaceState(null, '', location.pathname);
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal menerima undangan.';
    } finally {
      busy = false;
    }
  }
</script>

<header class="flex items-center justify-between border-b border-slate-200 bg-white px-6 py-3">
  <a href="/login" class="flex items-center gap-2"><img src={logo()} alt="" class="logo h-9 w-auto max-w-40 object-contain" /><BrandName /></a>
  <ThemeButton />
</header>
<main class="grid place-items-center p-6 pt-16">
  <div class="card card-pad w-full max-w-sm">
    <p class="card-title">Undangan {appName()}</p>
    {#if done}
      <p class="mt-3 text-sm text-success">Undangan diterima. Silakan masuk dengan email {info?.email}.</p>
      <a class="btn btn-primary mt-5 w-full" href="/login">Masuk</a>
    {:else if info}
      <p class="mt-2 text-sm text-muted">Anda diundang ke <b>{info.company_name}</b> sebagai <b>{info.role}</b> dengan email <b>{info.email}</b>.</p>
      <form class="mt-4 space-y-3" onsubmit={accept}>
        {#if !info.account_exists}
          <div><label class="label" for="inv-name">Nama lengkap</label><input class="input" id="inv-name" maxlength="200" bind:value={name} required /></div>
          <div><label class="label" for="inv-pass">Buat kata sandi (min. 8 karakter)</label><input class="input" id="inv-pass" type="password" minlength="8" autocomplete="new-password" bind:value={password} required /></div>
        {:else}
          <div><label class="label" for="inv-pass">Kata sandi akun Anda</label><input class="input" id="inv-pass" type="password" autocomplete="current-password" bind:value={password} required /></div>
        {/if}
        {#if error}<p class="text-sm text-danger">{error}</p>{/if}
        <button class="btn btn-primary w-full" disabled={busy}>{busy ? 'Memproses…' : 'Terima undangan'}</button>
      </form>
    {:else if error}
      <p class="mt-3 text-sm text-danger">{error}</p>
      <a class="btn btn-outline mt-5 w-full" href="/login">Ke halaman masuk</a>
    {:else}
      <p class="mt-3 text-sm text-muted">Memuat undangan…</p>
    {/if}
  </div>
</main>
