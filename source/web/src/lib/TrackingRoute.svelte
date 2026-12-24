<script lang="ts">
  // Rute satu sesi: peta, ringkasan, dan urutan kunjungan.
  import { onMount } from 'svelte';
  import { errText } from '#lib/act';
  import { api } from '#lib/api';
  import TrackingMap from '#lib/TrackingMap.svelte';
  import { clock, day, duration, km, type Route } from '#lib/tracking';

  let { id, onback }: { id: string; onback: () => void } = $props();
  let route = $state.raw<Route | null>(null);
  let error = $state('');

  async function load() {
    error = '';
    try { route = await api<Route>(`/api/v1/tracking/sessions/${id}/route`); } catch (err) { error = errText(err, 'Gagal memuat rute.'); }
  }
  onMount(load);
</script>

<div class="mt-4 flex flex-wrap items-center gap-3">
  <button class="btn btn-outline" onclick={onback}>Kembali</button>
  {#if route}<div><h2 class="font-semibold">{route.session.employee_name}</h2><p class="text-sm text-slate-500">{day(route.session.start_at)}, {clock(route.session.start_at)} sampai {route.session.end_at ? clock(route.session.end_at) : 'sekarang'}</p></div>{/if}
</div>
{#if error}<p class="mt-6 text-center text-sm text-danger" role="alert">{error} <button class="btn btn-outline btn-sm ml-2" onclick={load}>Muat ulang</button></p>
{:else if !route}<p class="mt-6 text-sm text-muted">Memuat…</p>
{:else}
  <section class="card mt-4 grid overflow-hidden lg:h-[calc(100vh-13rem)] lg:min-h-[28rem] lg:grid-cols-[21rem_1fr]">
    <div class="flex min-h-0 flex-col overflow-y-auto border-b border-slate-200 lg:border-b-0 lg:border-r">
      <dl class="grid grid-cols-3 gap-2 border-b border-slate-200 p-4 text-center">
        <div><dt class="text-xs text-slate-500">Jarak</dt><dd class="font-semibold tabular-nums">{km(route.session.distance_m)}</dd></div>
        <div><dt class="text-xs text-slate-500">Kunjungan</dt><dd class="font-semibold tabular-nums">{route.visits.length}</dd></div>
        <div><dt class="text-xs text-slate-500">Titik lokasi</dt><dd class="font-semibold tabular-nums">{route.points.length}</dd></div>
      </dl>
      <ol class="divide-y divide-slate-200">
        {#each route.visits as v, i (v.id)}
          <li class="!mb-0 flex gap-3 px-4 py-3 text-sm"><span class="grid h-6 w-6 flex-none place-items-center rounded-full bg-violet-600 text-xs font-semibold text-white">{i + 1}</span>
            <div class="min-w-0"><p class="font-medium">{v.client_name || 'Klien dihapus'}</p><p class="text-xs text-slate-500">{clock(v.arrived_at)} sampai {v.left_at ? `${clock(v.left_at)}, ${duration(v.duration_min)}` : 'sekarang'}</p>{#if v.notes}<p class="mt-1 text-xs">{v.notes}</p>{/if}{#if v.latitude == null}<p class="mt-1 text-xs text-slate-500">Tanpa lokasi GPS</p>{/if}</div></li>
        {:else}<li class="!mb-0 p-6 text-center text-sm text-slate-500">Tidak ada kunjungan klien di sesi ini.</li>{/each}
      </ol>
      {#if route.points.length}
        <details class="border-t border-slate-200 p-4 text-sm"><summary class="cursor-pointer !normal-case font-medium">Daftar titik lokasi</summary>
          <ul class="mt-2 text-xs tabular-nums text-slate-500">{#each route.points as p, i (i)}<li class="!mb-0 flex justify-between gap-2 py-1"><span>{clock(p.recorded_at)}</span><span>{p.latitude.toFixed(5)}, {p.longitude.toFixed(5)}</span><span>±{Math.round(p.accuracy_m)} m</span></li>{/each}</ul></details>
      {/if}
    </div>
    <div class="relative h-96 min-w-0 lg:h-auto">
      <TrackingMap {route} />
      {#if !route.points.length}<p class="absolute inset-x-0 top-4 z-10 mx-auto w-fit rounded-lg border border-slate-200 bg-white px-3 py-2 text-sm shadow">Belum ada titik lokasi. Titik rute disimpan 90 hari.</p>{/if}
    </div>
  </section>
{/if}
