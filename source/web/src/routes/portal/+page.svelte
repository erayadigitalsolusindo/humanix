<script lang="ts">
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import { notify } from '#lib/alerts.svelte.ts';
  import { ApiError } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import { brand } from '#lib/brand.svelte.ts';
  import ThemeButton from '#lib/ThemeButton.svelte';

  // Pemilih aplikasi, di luar kerangka jendela (app). Kartu mengikuti akses akun di perusahaan aktif.
  let ready = $state(false);
  const card = 'card card-pad flex items-center gap-4';
  const link = `${card} transition hover:border-primary-400 focus-visible:outline-2 focus-visible:outline-primary-400`;

  onMount(async () => {
    await auth.init();
    if (!auth.me) return goto('/login', { replaceState: true });
    ready = true;
  });

  async function changeCompany(e: Event) {
    const el = e.target as HTMLSelectElement;
    try {
      await auth.switchCompany(el.value);
      await auth.load();
    } catch (err) {
      el.value = auth.me?.company_id ?? '';
      notify('danger', err instanceof ApiError ? err.message : 'Gagal mengganti perusahaan.');
    }
  }

  async function logout() {
    await auth.logout();
    sessionStorage.removeItem('wins');
    await goto('/login', { replaceState: true });
  }
</script>

<svelte:head><title>Portal · {brand.name}</title></svelte:head>

{#snippet body(icon: string, name: string, desc: string)}
  <span class="flex h-12 w-12 shrink-0 items-center justify-center rounded-xl bg-primary-800 text-xl text-white"><i class="icon-{icon}" aria-hidden="true"></i></span>
  <span class="min-w-0 flex-1"><span class="block font-bold text-slate-800">{name}</span><span class="block text-sm text-muted">{desc}</span></span>
{/snippet}

{#if ready && auth.me}
  <header class="flex flex-wrap items-center gap-3 border-b border-slate-200 bg-white px-6 py-3">
    <span class="flex items-center gap-2"><img src={brand.logo || '/logo.webp'} alt="" class="logo h-9 w-auto max-w-40 object-contain" /><span class="font-bold text-primary-900">Portal Eraya</span></span>
    {#if auth.companies.length > 1}
      <select class="input w-56 max-w-full" aria-label="Perusahaan aktif" value={auth.me.company_id} onchange={changeCompany}>
        {#each auth.companies as c (c.id)}<option value={c.id}>{c.name}</option>{/each}
      </select>
    {/if}
    <span class="flex-1"></span>
    <ThemeButton />
    <button class="btn btn-outline" onclick={logout}><i class="icon-log-out" aria-hidden="true"></i>Keluar</button>
  </header>
  <main class="mx-auto max-w-3xl p-6 pt-12">
    <h1 class="text-2xl font-semibold">Halo, {auth.me.account.name}</h1>
    <p class="mt-1 text-sm text-muted">Pilih aplikasi yang ingin dibuka.</p>
    <div class="mt-6 grid gap-4 sm:grid-cols-2">
      {#if auth.hr}
        <a href="/" class={link}>{@render body('users', 'Eraya HR', 'Karyawan, kehadiran, dan penggajian.')}</a>
      {/if}
      {#if auth.ias}
        {#if auth.me.ias_web_url}
          <a href={auth.me.ias_web_url + (auth.me.ias_sso ? '/auth/eraya/start' : '')} target="_blank" rel="noopener" class={link}>{@render body('calculator', 'IAS', auth.me.ias_sso ? 'Akuntansi dan pajak. Langsung masuk dengan akun ini; dibuka di tab baru.' : 'Akuntansi dan pajak. Masuk dengan akun IAS Anda; dibuka di tab baru.')}</a>
        {:else}
          <div class={card}>{@render body('calculator', 'IAS', 'Alamat IAS belum diatur di server. Hubungi admin (IAS_WEB_URL).')}</div>
        {/if}
      {/if}
    </div>
    {#if !auth.hr && !auth.ias}
      <p class="card card-pad text-sm text-muted">Akun Anda belum punya akses ke aplikasi web di perusahaan ini. Hubungi admin HR.</p>
    {/if}
  </main>
{:else}
  <p class="p-8 text-sm text-muted">Memuat…</p>
{/if}
