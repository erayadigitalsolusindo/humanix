<script lang="ts">
  import { auth } from '#lib/auth.svelte';
  import TrackingHistory from '#lib/TrackingHistory.svelte';
  import TrackingIncentive from '#lib/TrackingIncentive.svelte';
  import TrackingLive from '#lib/TrackingLive.svelte';
  import TrackingRoute from '#lib/TrackingRoute.svelte';

  // Posisi dan rute GPS hanya untuk pemegang izin menyetujui (atasan/HR).
  const tabs = $derived([...(auth.can('tracking', 'approve') ? [{ id: 'live', label: 'Peta langsung' }] : []), { id: 'history', label: 'Riwayat perjalanan' }, { id: 'incentive', label: 'Insentif' }]);
  let picked = $state('');
  let routeId = $state<string | null>(null);
  const tab = $derived(tabs.some((t) => t.id === picked) ? picked : tabs[0].id);
</script>

<div>
  <h1 class="text-xl font-semibold">Live Tracking</h1>
  <p class="text-sm text-slate-500">Posisi karyawan lapangan selama jam kerja, rute perjalanan, dan kunjungan klien.</p>
</div>

{#if !auth.can('tracking', 'view')}
  <p class="mt-6 text-sm text-muted">Peran Anda tidak memiliki izin melihat live tracking.</p>
{:else}
  <div class="tabs-bar mt-3">
    {#each tabs as t (t.id)}<button class="tab {tab === t.id ? 'active' : ''}" onclick={() => { picked = t.id; routeId = null; }}><span data-noicon>{t.label}</span></button>{/each}
  </div>
  {#if routeId}<TrackingRoute id={routeId} onback={() => (routeId = null)} />
  {:else if tab === 'live'}<TrackingLive onroute={(id) => (routeId = id)} />
  {:else if tab === 'history'}<TrackingHistory onroute={(id) => (routeId = id)} />
  {:else}<TrackingIncentive canEdit={auth.can('tracking', 'edit')} />{/if}
{/if}
