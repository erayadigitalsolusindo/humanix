<script lang="ts">
  import '../app.css';
  import { onMount } from 'svelte';
  import { page } from '$app/state';
  import Alerts from '#lib/Alerts.svelte';
  import DatePicker from '#lib/DatePicker.svelte';
  import SelectSearch from '#lib/SelectSearch.svelte';
  import { startEnhance } from '#lib/enhance.ts';
  import { initTheme } from '#lib/theme.svelte.ts';

  let { children } = $props();
  // Dokumentasi publik punya tampilan sendiri; peningkatan UI IAS tidak dipasang di sana.
  const docs = $derived(page.url.pathname.startsWith('/developers'));

  onMount(() => {
    initTheme();
    // Jendela (iframe), induk, dan tab lain satu origin: tema disinkronkan lewat event storage.
    const sync = (e: StorageEvent) => { if (e.key === 'theme') initTheme(); };
    window.addEventListener('storage', sync);
    return () => window.removeEventListener('storage', sync);
  });
  $effect(() => { if (!docs) return startEnhance(); });
</script>

{#if docs}
  {@render children()}
{:else}
  <div class="min-h-screen bg-slate-50 text-slate-800">
    {@render children()}
    <SelectSearch /><DatePicker /><Alerts />
  </div>
{/if}
