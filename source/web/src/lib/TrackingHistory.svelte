<script lang="ts">
  // Riwayat perjalanan per sesi, atau rekapnya per karyawan, pada rentang tanggal yang sama.
  import { onMount } from 'svelte';
  import { act, errText } from '#lib/act';
  import { api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import { download } from '#lib/download';
  import { activeEmployees, type EmployeeOption } from '#lib/employee';
  import { clock, day, duration, km, type ReportRow, type Session } from '#lib/tracking';

  let { onroute }: { onroute: (sessionId: string) => void } = $props();
  const today = new Date().toLocaleDateString('sv-SE', { timeZone: 'Asia/Jakarta' });
  let from = $state(`${today.slice(0, 7)}-01`);
  let to = $state(today);
  let employee = $state('');
  let view = $state<'sessions' | 'report'>('sessions');
  let employees = $state.raw<EmployeeOption[]>([]);
  let sessions = $state.raw<Session[]>([]);
  let report = $state.raw<ReportRow[]>([]);
  let loading = $state(true);
  let error = $state('');

  const canRoute = $derived(auth.can('tracking', 'approve'));
  const query = $derived(new URLSearchParams({ from, to, ...(employee ? { employee_id: employee } : {}) }).toString());
  const sum = (k: 'sessions' | 'duration_min' | 'distance_m' | 'visits' | 'visit_minutes') => report.reduce((n, r) => n + r[k], 0);
  let seq = 0;

  async function load(q: string) {
    const mine = ++seq;
    loading = true;
    error = '';
    try {
      const [s, r] = await Promise.all([api<{ items: Session[] }>(`/api/v1/tracking/sessions?${q}`), api<{ items: ReportRow[] }>(`/api/v1/tracking/reports?${q}`)]);
      if (mine !== seq) return; // saringan sudah berganti lagi
      sessions = s.items;
      report = r.items;
    } catch (err) {
      if (mine === seq) error = errText(err, 'Gagal memuat riwayat perjalanan.');
    } finally {
      if (mine === seq) loading = false;
    }
  }
  $effect(() => { if (from && to) load(query); });
  onMount(() => { if (auth.can('employees', 'view')) activeEmployees().then((l) => (employees = l), () => undefined); }); // saringan karyawan opsional

  const save = () => act(() => download(`/api/v1/tracking/reports?${query}&format=csv`, `laporan-live-tracking-${from}-${to}.csv`), 'Laporan diunduh.', 'Gagal mengunduh laporan.');
</script>

<section class="card mt-4 overflow-hidden">
  <div class="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 p-3">
    <div class="flex gap-1" role="group" aria-label="Tampilan">
      {#each [['sessions', 'Per perjalanan'], ['report', 'Rekap per karyawan']] as const as [k, label] (k)}<button data-noicon class="whitespace-nowrap rounded-lg px-3 py-1.5 text-sm !normal-case {view === k ? 'bg-primary-100 font-medium text-primary-900' : 'hover:bg-slate-100'}" aria-pressed={view === k} onclick={() => (view = k)}>{label}</button>{/each}
    </div>
    <div class="flex flex-wrap items-center gap-2">
      <div class="w-40"><label class="label" for="th-from">Dari</label><input class="input" id="th-from" type="date" max={to} bind:value={from} /></div>
      <div class="w-40"><label class="label" for="th-to">Sampai</label><input class="input" id="th-to" type="date" min={from} bind:value={to} /></div>
      {#if employees.length}<select class="input !w-auto max-w-56" aria-label="Karyawan" bind:value={employee}><option value="">Semua karyawan</option>{#each employees as e (e.id)}<option value={e.id}>{e.name}</option>{/each}</select>{/if}
      {#if view === 'report'}<button class="btn btn-outline" data-noicon disabled={!report.length} onclick={save}>Unduh CSV</button>{/if}
    </div>
  </div>
  {#if error}<p class="p-8 text-center text-sm text-danger" role="alert">{error} <button class="btn btn-outline btn-sm ml-2" onclick={() => load(query)}>Muat ulang</button></p>
  {:else if loading && !sessions.length}<p class="p-8 text-center text-sm text-slate-500">Memuat…</p>
  {:else}
    <div class="overflow-x-auto {loading ? 'opacity-60' : ''}">
      <table class="table" data-nofilter>
        {#if view === 'sessions'}
          <thead><tr><th>Karyawan</th><th>Tanggal</th><th>Waktu</th><th class="!text-right">Jarak</th><th class="!text-right">Kunjungan</th><th>Status</th><th><span class="sr-only">Aksi</span></th></tr></thead>
          <tbody>
            {#each sessions as s (s.id)}
              <tr><td><p class="font-medium">{s.employee_name}</p><p class="text-xs text-slate-500">{s.department || 'Tanpa departemen'}</p></td><td>{day(s.start_at)}</td><td class="tabular-nums">{clock(s.start_at)} – {s.end_at ? clock(s.end_at) : 'sekarang'}</td>
                <td class="text-right tabular-nums">{km(s.distance_m)}</td><td class="text-right tabular-nums">{s.visit_count}</td><td><span class="badge {s.status === 'active' ? 'badge-success' : 'badge-neutral'}">{s.status === 'active' ? 'Berjalan' : 'Selesai'}</span></td>
                <td class="w-px text-right">{#if canRoute}<button class="btn btn-outline btn-sm" data-noicon onclick={() => onroute(s.id)}>Lihat rute</button>{/if}</td></tr>
            {:else}<tr><td colspan="7" class="!py-12 text-center text-slate-500">Tidak ada perjalanan pada tanggal ini.</td></tr>{/each}
          </tbody>
        {:else}
          <thead><tr><th>Karyawan</th><th class="!text-right">Sesi</th><th class="!text-right">Durasi tugas</th><th class="!text-right">Jarak</th><th class="!text-right">Kunjungan</th><th class="!text-right">Durasi kunjungan</th></tr></thead>
          <tbody>
            {#each report as r (r.employee_id)}
              <tr><td class="font-medium">{r.employee_name}</td><td class="text-right tabular-nums">{r.sessions}</td><td class="text-right tabular-nums">{duration(r.duration_min)}</td><td class="text-right tabular-nums">{km(r.distance_m)}</td><td class="text-right tabular-nums">{r.visits}</td><td class="text-right tabular-nums">{duration(r.visit_minutes)}</td></tr>
            {:else}<tr><td colspan="6" class="!py-12 text-center text-slate-500">Tidak ada perjalanan pada tanggal ini.</td></tr>{/each}
          </tbody>
          {#if report.length > 1}<tfoot><tr class="border-t-2 border-slate-300 bg-slate-50 font-semibold"><td>Total {report.length} karyawan</td><td class="text-right tabular-nums">{sum('sessions')}</td><td class="text-right tabular-nums">{duration(sum('duration_min'))}</td><td class="text-right tabular-nums">{km(sum('distance_m'))}</td><td class="text-right tabular-nums">{sum('visits')}</td><td class="text-right tabular-nums">{duration(sum('visit_minutes'))}</td></tr></tfoot>{/if}
        {/if}
      </table>
    </div>
    {#if view === 'sessions' && sessions.length >= 300}<p class="border-t border-slate-200 px-3 py-2 text-xs text-slate-500">Menampilkan 300 perjalanan terbaru. Persempit tanggal untuk melihat yang lebih lama.</p>{/if}
  {/if}
</section>
