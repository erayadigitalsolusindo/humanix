<script lang="ts">
  // Posisi terkini semua karyawan yang sedang bertugas. Peta diperbarui tanpa memuat ulang halaman.
  import { onMount } from 'svelte';
  import { errText } from '#lib/act';
  import { api } from '#lib/api';
  import { initials } from '#lib/employee';
  import TrackingMap from '#lib/TrackingMap.svelte';
  import { ago, clock, km, liveStatus, type Live } from '#lib/tracking';
  import { onScreen } from '#lib/wins.ts';

  const EVERY = 30_000;
  let { onroute }: { onroute: (sessionId: string) => void } = $props();
  let items = $state.raw<Live[]>([]);
  let loading = $state(true);
  let error = $state('');
  let updated = $state(0);
  let search = $state('');
  let status = $state('');
  let selected = $state<string | null>(null);

  const count = (s: string) => items.filter((x) => x.status === s).length;
  const rows = $derived(items.filter((x) => (!status || x.status === status) && `${x.employee_name} ${x.department} ${x.client_name ?? ''}`.toLowerCase().includes(search.trim().toLowerCase())));
  const picked = $derived(items.find((x) => x.session_id === selected));

  async function load() {
    try {
      items = (await api<{ items: Live[] }>('/api/v1/tracking/live')).items;
      updated = Date.now();
      error = '';
    } catch (err) {
      error = errText(err, 'Gagal memperbarui posisi.');
    } finally {
      loading = false;
    }
  }
  onMount(() => {
    load();
    const timer = setInterval(() => { if (onScreen()) load(); }, EVERY); // tertutup modul lain = tidak menarik data
    return () => clearInterval(timer);
  });
</script>

{#if loading}<p class="mt-6 text-sm text-muted">Memuat…</p>
{:else}
  <section class="card mt-4 grid overflow-hidden lg:h-[calc(100vh-11rem)] lg:min-h-[30rem] lg:grid-cols-[21rem_1fr]">
    <div class="flex min-h-0 flex-col border-b border-slate-200 lg:border-b-0 lg:border-r">
      <div class="space-y-2 border-b border-slate-200 p-3">
        <div class="flex items-center justify-between gap-2 text-xs text-slate-500">
          {#if error}<span class="text-danger" role="alert">{error}{updated ? ` Data terakhir ${clock(new Date(updated).toISOString())}.` : ''}</span>{:else}<span>Diperbarui {clock(new Date(updated).toISOString())}, otomatis tiap 30 detik</span>{/if}
          <button class="btn btn-outline btn-sm" data-noicon onclick={load}>Perbarui</button>
        </div>
        <div class="relative"><i class="icon-search absolute left-2.5 top-1/2 -translate-y-1/2 text-slate-400" aria-hidden="true"></i><input type="search" class="input !pl-8" placeholder="Cari karyawan atau klien…" aria-label="Cari karyawan" data-nofl bind:value={search} /></div>
        <div class="flex flex-wrap gap-1" role="group" aria-label="Saring status">
          {#each [['', 'Semua', items.length], ...Object.entries(liveStatus).map(([k, v]) => [k, v.label, count(k)])] as [k, label, n] (k)}
            {#if !k || n || status === k}<button data-noicon class="rounded-full border px-2.5 py-1 text-xs !normal-case {status === k ? 'border-primary-600 bg-primary-100 font-medium text-primary-900' : 'border-slate-200 hover:bg-slate-100'}" aria-pressed={status === k} title={liveStatus[k]?.help} onclick={() => (status = String(k))}>{label} {n}</button>{/if}
          {/each}
        </div>
      </div>
      <ul class="max-h-72 min-h-0 flex-1 divide-y divide-slate-200 overflow-y-auto lg:max-h-none">
        {#each rows as p (p.session_id)}
          {@const st = liveStatus[p.status] ?? liveStatus.stale}
          <li class="!mb-0"><button data-noicon class="flex w-full items-start gap-3 px-3 py-2.5 text-left !normal-case {selected === p.session_id ? 'bg-primary-50' : 'hover:bg-slate-50'}" aria-pressed={selected === p.session_id} onclick={() => (selected = selected === p.session_id ? null : p.session_id)}>
            <span class="grid h-8 w-8 flex-none place-items-center rounded-full text-xs font-semibold text-white" style="background:{st.color}" aria-hidden="true">{initials(p.employee_name)}</span>
            <span class="min-w-0 flex-1">
              <span class="flex items-center justify-between gap-2"><span class="truncate text-sm font-medium">{p.employee_name}</span><span class="badge {st.badge}">{st.label}</span></span>
              <span class="mt-0.5 block truncate text-xs text-slate-500">{p.client_name ? `Di ${p.client_name} sejak ${clock(p.visit_arrived_at)}` : p.department || 'Tanpa departemen'}</span>
              <span class="block text-xs tabular-nums text-slate-500">{p.last_at ? `Lokasi ${ago(p.last_at, updated)}, ${km(p.distance_m)}` : `Mulai ${clock(p.start_at)}`}</span>
            </span>
          </button></li>
        {:else}<li class="!mb-0 p-8 text-center text-sm text-slate-500">{items.length ? 'Tidak ada karyawan yang cocok.' : 'Belum ada yang bertugas. Karyawan muncul di sini setelah absen masuk lewat aplikasi mobile.'}</li>{/each}
      </ul>
    </div>
    <div class="relative h-96 min-w-0 lg:h-auto">
      <TrackingMap people={rows} {selected} onselect={(id) => (selected = id)} />
      {#if picked}
        <div class="absolute inset-x-3 bottom-6 z-10 mx-auto flex max-w-xl flex-wrap items-center justify-between gap-3 rounded-xl border border-slate-200 bg-white p-3 text-sm shadow-lg">
          <div class="min-w-0"><p class="font-semibold">{picked.employee_name}</p><p class="text-xs text-slate-500">Mulai {clock(picked.start_at)}, menempuh {km(picked.distance_m)}, lokasi terakhir {ago(picked.last_at, updated)}</p></div>
          <div class="flex gap-2"><button class="btn btn-primary btn-sm" data-noicon onclick={() => onroute(picked.session_id)}>Lihat rute</button>
            {#if picked.last_lat != null}<a class="btn btn-outline btn-sm" data-noicon href="https://www.openstreetmap.org/?mlat={picked.last_lat}&mlon={picked.last_lng}#map=17/{picked.last_lat}/{picked.last_lng}" target="_blank" rel="noreferrer">OpenStreetMap</a>{/if}
            <button class="btn btn-ghost btn-sm" data-noicon aria-label="Tutup rincian {picked.employee_name}" onclick={() => (selected = null)}>Tutup</button></div>
        </div>
      {/if}
    </div>
  </section>
  <p class="mt-2 text-xs text-slate-500">Aplikasi mobile mengirim lokasi tiap ±5 menit, hanya selama jam kerja (setelah absen masuk sampai absen pulang).</p>
{/if}
