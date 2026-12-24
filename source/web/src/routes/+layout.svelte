<script lang="ts">
  import '../app.css';
  import { onMount } from 'svelte';
  import { page } from '$app/state';
  import Alerts from '#lib/Alerts.svelte';
  import DatePicker from '#lib/DatePicker.svelte';
  import SelectSearch from '#lib/SelectSearch.svelte';
  import { applyCachedBrand, brand, loadBrand } from '#lib/brand.svelte.ts';
  import { startEnhance } from '#lib/enhance.ts';
  import SessionGuard from '#lib/SessionGuard.svelte';
  import { initTheme } from '#lib/theme.svelte.ts';
  import { embedded } from '#lib/tokens';

  let { children } = $props();
  // Dokumentasi publik punya tampilan sendiri; peningkatan UI IAS tidak dipasang di sana.
  const docs = $derived(page.url.pathname.startsWith('/developers'));

  // Kunjungan pertama menunggu merek dulu supaya logo bawaan tidak sempat terlihat.
  let branded = $state(applyCachedBrand() || embedded);
  if (!embedded) loadBrand().finally(() => (branded = true));

  onMount(() => {
    initTheme();
    // Jendela (iframe), induk, dan tab lain satu origin: tema dan merek disinkronkan lewat event storage.
    const sync = (e: StorageEvent) => { if (e.key === 'theme') initTheme(); if (e.key === 'brand') applyCachedBrand(); };
    window.addEventListener('storage', sync);
    return () => window.removeEventListener('storage', sync);
  });
  $effect(() => { if (!docs) return startEnhance(); });
</script>

<svelte:head>{#if brand.favicon}<link rel="icon" href={brand.favicon} />{/if}</svelte:head>

{#if docs}
  {@render children()}
{:else}
  <div class="min-h-screen bg-slate-50 text-slate-800">
    {#if branded}<SessionGuard>{@render children()}</SessionGuard>{/if}
    <SelectSearch /><DatePicker /><Alerts />
  </div>
{/if}
