<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import { ApiError, api } from '#lib/api';
  import MoneyInput from '#lib/MoneyInput.svelte';
  import { auth } from '#lib/auth.svelte';
  import Icon from '#lib/Icon.svelte';
  import { API_BASE, getAccessToken } from '#lib/tokens';

  type LiveItem = {
    session_id: string;
    employee_id: string;
    employee_name: string;
    department: string;
    start_at: string;
    distance_m: number;
    point_count: number;
    last_lat: number | null;
    last_lng: number | null;
    last_at: string | null;
    status: string;
    visit_id?: string;
    client_name?: string;
    visit_arrived_at?: string;
  };
  type Session = {
    id: string;
    employee_id: string;
    employee_name: string;
    department: string;
    start_at: string;
    end_at?: string | null;
    status: string;
    distance_m: number;
    point_count: number;
    visit_count: number;
  };
  type Point = { latitude: number; longitude: number; accuracy_m: number; speed_mps?: number | null; recorded_at: string };
  type Visit = {
    id: string;
    client_name: string;
    arrived_at: string;
    left_at?: string | null;
    duration_min?: number | null;
    notes?: string;
  };
  type Route = { session: Session; points: Point[]; visits: Visit[] };
  type ReportRow = {
    employee_id: string;
    employee_name: string;
    sessions: number;
    duration_min: number;
    distance_m: number;
    points: number;
    visits: number;
    visit_minutes: number;
  };
  type Settings = { incentive_per_km: number; incentive_per_visit: number };
  type Employee = { id: string; name: string; employee_no: string };

  function localDate(d = new Date()): string {
    return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
  }

  let loading = $state(true);
  let busy = $state(false);
  let error = $state('');
  let message = $state('');

  let live = $state<LiveItem[]>([]);
  let selectedSession = $state('');
  let sessions = $state<Session[]>([]);
  let route = $state<Route | null>(null);
  let report = $state<ReportRow[]>([]);
  let settings = $state<Settings>({ incentive_per_km: 0, incentive_per_visit: 0 });
  let employees = $state<Employee[]>([]);

  let sessFrom = $state(localDate());
  let sessTo = $state(localDate());
  let sessEmployee = $state('');
  let repFrom = $state(localDate(new Date(new Date().getFullYear(), new Date().getMonth(), 1)));
  let repTo = $state(localDate());
  let repEmployee = $state('');

  let timer: ReturnType<typeof setInterval> | undefined;

  const canView = $derived(auth.can('attendance', 'view'));
  const canApprove = $derived(auth.can('attendance', 'approve'));
  const canEdit = $derived(auth.can('attendance', 'edit'));

  const selectedLive = $derived(live.find((x) => x.session_id === selectedSession) ?? live[0] ?? null);
  const mapUrl = $derived(
    selectedLive?.last_lat != null && selectedLive?.last_lng != null
      ? `https://www.openstreetmap.org/export/embed.html?bbox=${selectedLive.last_lng - 0.01},${selectedLive.last_lat - 0.01},${selectedLive.last_lng + 0.01},${selectedLive.last_lat + 0.01}&layer=mapnik&marker=${selectedLive.last_lat},${selectedLive.last_lng}`
      : ''
  );

  const liveBadge: Record<string, [string, string]> = {
    active: ['Aktif', 'badge-success'],
    idle: ['Diam', 'badge-warning'],
    stale: ['Sinyal lama', 'badge-warning'],
    no_signal: ['Belum ada titik', 'badge-neutral']
  };

  function rp(n: number | null | undefined): string {
    return 'Rp ' + (n ?? 0).toLocaleString('id-ID');
  }
  function km(m: number): string {
    return `${((m ?? 0) / 1000).toFixed(2)} km`;
  }
  function fmtTime(iso?: string | null): string {
    if (!iso) return '—';
    return new Date(iso).toLocaleString('id-ID', { dateStyle: 'short', timeStyle: 'short' });
  }
  function fmtMinutes(m?: number | null): string {
    if (m == null) return '—';
    return `${Math.floor(m / 60)}j ${m % 60}m`;
  }
  function fail(err: unknown, fallback: string): string {
    let msg = err instanceof ApiError ? err.message : fallback;
    if (err instanceof ApiError && err.details?.fields) {
      msg += ' ' + Object.entries(err.details.fields as Record<string, string>).map(([k, v]) => `${k}: ${v}`).join('; ');
    }
    return msg;
  }
  function qs(params: Record<string, string>): string {
    const q = new URLSearchParams();
    for (const [k, v] of Object.entries(params)) if (v) q.set(k, v);
    return q.toString();
  }

  async function loadLive() {
    if (!canApprove) return;
    try {
      const res = await api<{ items: LiveItem[] }>('/api/v1/tracking/live');
      live = res.items;
    } catch (err) {
      error = fail(err, 'Gagal memuat posisi live.');
    }
  }

  async function loadSessions() {
    try {
      const res = await api<{ items: Session[] }>(`/api/v1/tracking/sessions?${qs({ from: sessFrom, to: sessTo, employee_id: sessEmployee })}`);
      sessions = res.items;
    } catch (err) {
      error = fail(err, 'Gagal memuat riwayat rute.');
    }
  }

  async function loadReport() {
    try {
      const res = await api<{ items: ReportRow[] }>(`/api/v1/tracking/reports?${qs({ from: repFrom, to: repTo, employee_id: repEmployee })}`);
      report = res.items;
    } catch (err) {
      error = fail(err, 'Gagal memuat laporan live tracking.');
    }
  }

  async function loadSettings() {
    try {
      settings = await api<Settings>('/api/v1/tracking/settings');
    } catch {
      /* izin view saja; nilai default 0 */
    }
  }

  async function refreshAll() {
    busy = true;
    error = '';
    message = '';
    try {
      await Promise.all([loadLive(), loadSessions(), loadReport(), loadSettings()]);
    } finally {
      busy = false;
    }
  }

  async function openRoute(id: string) {
    if (!canApprove) return;
    busy = true;
    error = '';
    try {
      route = await api<Route>(`/api/v1/tracking/sessions/${id}/route`);
    } catch (err) {
      error = fail(err, 'Gagal memuat rute.');
    } finally {
      busy = false;
    }
  }

  async function saveSettings() {
    busy = true;
    error = '';
    message = '';
    try {
      settings = await api<Settings>('/api/v1/tracking/settings', {
        method: 'PUT',
        body: JSON.stringify({
          incentive_per_km: Number(settings.incentive_per_km) || 0,
          incentive_per_visit: Number(settings.incentive_per_visit) || 0
        })
      });
      message = 'Pengaturan insentif live tracking disimpan. Hitung ulang payroll draf agar insentif terbaru dipakai.';
    } catch (err) {
      error = fail(err, 'Gagal menyimpan pengaturan insentif.');
    } finally {
      busy = false;
    }
  }

  async function downloadReport() {
    error = '';
    try {
      const q = qs({ from: repFrom, to: repTo, employee_id: repEmployee, format: 'csv' });
      const res = await fetch(`${API_BASE}/api/v1/tracking/reports?${q}`, {
        headers: { Authorization: `Bearer ${getAccessToken() ?? ''}` }
      });
      if (!res.ok) throw new Error('Gagal mengunduh laporan.');
      const blob = await res.blob();
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = `laporan-live-tracking-${repFrom}-${repTo}.csv`;
      a.click();
      URL.revokeObjectURL(url);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Gagal mengunduh laporan.';
    }
  }

  onMount(async () => {
    if (!canView) {
      loading = false;
      return;
    }
    await refreshAll();
    if (auth.can('employees', 'view')) {
      try {
        const res = await api<{ items: Employee[] }>('/api/v1/employees?status=active&limit=200');
        employees = res.items;
      } catch {
        /* filter karyawan opsional */
      }
    }
    loading = false;
    timer = setInterval(() => {
      if (canApprove) loadLive();
    }, 30000);
  });

  onDestroy(() => {
    if (timer) clearInterval(timer);
  });
</script>

<div class="flex flex-wrap items-end justify-between gap-4">
  <div>
    <p class="text-xs font-semibold text-muted">Absensi / Live Tracking</p>
    <h1 class="mt-1 text-2xl font-extrabold tracking-tight">Live Tracking</h1>
    <p class="mt-1 text-sm text-muted">Pantau posisi karyawan lapangan, riwayat rute, jarak tempuh, kunjungan klien, dan insentif payroll.</p>
  </div>
  <button class="btn btn-outline" onclick={refreshAll} disabled={busy}><Icon name="refresh" /> Muat ulang</button>
</div>

{#if loading}
  <p class="mt-6 text-sm text-muted">Memuat…</p>
{:else if !canView}
  <p class="mt-6 text-sm text-muted">Peran Anda tidak memiliki izin melihat data live tracking.</p>
{:else}
  {#if message}<p class="mt-4 text-sm text-success">{message}</p>{/if}
  {#if error}<p class="mt-4 rounded-xl border border-danger/40 bg-danger-soft px-4 py-3 text-sm text-danger">{error}</p>{/if}

  <div class="card mt-5">
    <div class="card-head">
      <p class="card-title">Posisi real time ({live.length} sesi aktif)</p>
      <span class="text-xs text-muted">Diperbarui tiap 30 detik</span>
    </div>
    {#if !canApprove}
      <p class="p-4 text-sm text-muted">Peta real time membutuhkan izin menyetujui presensi (atasan/HR).</p>
    {:else if live.length === 0}
      <p class="p-4 text-sm text-muted">Belum ada sesi live tracking aktif.</p>
    {:else}
      <div class="grid gap-4 p-4 lg:grid-cols-5">
        <div class="table-wrap lg:col-span-3">
          <table class="table">
            <thead><tr><th>Karyawan</th><th>Status</th><th>Posisi terakhir</th><th>Jarak</th><th>Kunjungan</th><th></th></tr></thead>
            <tbody>
              {#each live as it (it.session_id)}
                <tr class={selectedSession === it.session_id ? 'bg-surface-2' : ''}>
                  <td>
                    <p class="font-medium">{it.employee_name}</p>
                    <p class="text-xs text-muted">{it.department || '—'} · mulai {fmtTime(it.start_at)}</p>
                  </td>
                  <td><span class="badge {(liveBadge[it.status] ?? ['—', 'badge-neutral'])[1]}">{(liveBadge[it.status] ?? [it.status, ''])[0]}</span></td>
                  <td>
                    {fmtTime(it.last_at)}
                    {#if it.last_lat != null && it.last_lng != null}
                      <p class="text-xs text-muted">{it.last_lat.toFixed(5)}, {it.last_lng.toFixed(5)}</p>
                    {/if}
                  </td>
                  <td>{km(it.distance_m)}<p class="text-xs text-muted">{it.point_count} titik</p></td>
                  <td>
                    {#if it.client_name}
                      <span class="badge badge-info">{it.client_name}</span>
                      <p class="text-xs text-muted">sejak {fmtTime(it.visit_arrived_at)}</p>
                    {:else}—{/if}
                  </td>
                  <td><button class="btn btn-ghost" onclick={() => (selectedSession = it.session_id)}>Peta</button></td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
        <div class="lg:col-span-2">
          {#if mapUrl && selectedLive}
            <p class="mb-2 text-sm font-semibold">{selectedLive.employee_name}</p>
            <iframe title={`Peta ${selectedLive.employee_name}`} src={mapUrl} class="h-72 w-full rounded-xl border border-line" loading="lazy"></iframe>
            <a class="mt-2 inline-block text-xs text-primary underline" href={`https://www.openstreetmap.org/?mlat=${selectedLive.last_lat}&mlon=${selectedLive.last_lng}#map=17/${selectedLive.last_lat}/${selectedLive.last_lng}`} target="_blank" rel="noreferrer">Buka di OpenStreetMap</a>
          {:else}
            <p class="text-sm text-muted">Pilih karyawan yang sudah mengirim titik lokasi untuk melihat peta.</p>
          {/if}
        </div>
      </div>
    {/if}
  </div>

  <div class="card mt-5">
    <div class="card-head">
      <p class="card-title">Riwayat rute harian</p>
    </div>
    <form class="grid gap-3 p-4 md:grid-cols-5" onsubmit={(e) => { e.preventDefault(); loadSessions(); }}>
      <div><label class="label" for="tr-from">Dari</label><input class="input" id="tr-from" type="date" bind:value={sessFrom} /></div>
      <div><label class="label" for="tr-to">Sampai</label><input class="input" id="tr-to" type="date" bind:value={sessTo} /></div>
      <div class="md:col-span-2">
        <label class="label" for="tr-emp">Karyawan</label>
        <select class="input" id="tr-emp" bind:value={sessEmployee}>
          <option value="">Semua karyawan</option>
          {#each employees as e (e.id)}<option value={e.id}>{e.name}</option>{/each}
        </select>
      </div>
      <div class="flex items-end"><button class="btn btn-outline w-full" disabled={busy}>Tampilkan</button></div>
    </form>
    <div class="table-wrap">
      <table class="table">
        <thead><tr><th>Karyawan</th><th>Mulai</th><th>Selesai</th><th>Jarak</th><th>Titik</th><th>Kunjungan</th><th>Status</th><th></th></tr></thead>
        <tbody>
          {#each sessions as s (s.id)}
            <tr>
              <td><p class="font-medium">{s.employee_name}</p><p class="text-xs text-muted">{s.department || '—'}</p></td>
              <td>{fmtTime(s.start_at)}</td>
              <td>{fmtTime(s.end_at)}</td>
              <td class="font-semibold">{km(s.distance_m)}</td>
              <td>{s.point_count}</td>
              <td>{s.visit_count}</td>
              <td><span class="badge {s.status === 'active' ? 'badge-success' : 'badge-neutral'}">{s.status === 'active' ? 'Aktif' : 'Selesai'}</span></td>
              <td>
                {#if canApprove}
                  <button class="btn btn-ghost" onclick={() => openRoute(s.id)} disabled={busy}>Rute</button>
                {:else}
                  <span class="text-xs text-muted">Butuh izin persetujuan</span>
                {/if}
              </td>
            </tr>
          {:else}
            <tr><td colspan="8" class="text-center text-muted">Belum ada sesi live tracking pada rentang ini.</td></tr>
          {/each}
        </tbody>
      </table>
    </div>

    {#if route}
      <div class="border-t border-line p-4">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <p class="font-semibold">Rute {route.session.employee_name} · {fmtTime(route.session.start_at)} → {fmtTime(route.session.end_at)}</p>
          <button class="btn btn-ghost" onclick={() => (route = null)}>Tutup</button>
        </div>
        <p class="mt-1 text-sm text-muted">Jarak tempuh {km(route.session.distance_m)} · {route.points.length} titik · {route.visits.length} kunjungan</p>
        {#if route.visits.length > 0}
          <div class="table-wrap mt-3">
            <table class="table">
              <thead><tr><th>Klien</th><th>Tiba</th><th>Pulang</th><th>Durasi</th><th>Catatan</th></tr></thead>
              <tbody>
                {#each route.visits as v (v.id)}
                  <tr>
                    <td class="font-medium">{v.client_name || '—'}</td>
                    <td>{fmtTime(v.arrived_at)}</td>
                    <td>{fmtTime(v.left_at)}</td>
                    <td>{fmtMinutes(v.duration_min)}</td>
                    <td>{v.notes || '—'}</td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}
        <div class="table-wrap mt-3 max-h-72 overflow-y-auto">
          <table class="table">
            <thead><tr><th>Waktu</th><th>Latitude</th><th>Longitude</th><th>Akurasi</th><th>Kecepatan</th></tr></thead>
            <tbody>
              {#each route.points as p, i (i)}
                <tr>
                  <td>{fmtTime(p.recorded_at)}</td>
                  <td class="font-mono text-xs">{p.latitude.toFixed(5)}</td>
                  <td class="font-mono text-xs">{p.longitude.toFixed(5)}</td>
                  <td>{Math.round(p.accuracy_m)} m</td>
                  <td>{p.speed_mps != null ? `${p.speed_mps.toFixed(1)} m/s` : '—'}</td>
                </tr>
              {:else}
                <tr><td colspan="5" class="text-center text-muted">Belum ada titik lokasi pada sesi ini.</td></tr>
              {/each}
            </tbody>
          </table>
        </div>
      </div>
    {/if}
  </div>

  <div class="card mt-5">
    <div class="card-head">
      <p class="card-title">Laporan produktivitas lapangan</p>
      <button class="btn btn-ghost" onclick={downloadReport}>Unduh CSV</button>
    </div>
    <form class="grid gap-3 p-4 md:grid-cols-5" onsubmit={(e) => { e.preventDefault(); loadReport(); }}>
      <div><label class="label" for="lr-from">Dari</label><input class="input" id="lr-from" type="date" bind:value={repFrom} /></div>
      <div><label class="label" for="lr-to">Sampai</label><input class="input" id="lr-to" type="date" bind:value={repTo} /></div>
      <div class="md:col-span-2">
        <label class="label" for="lr-emp">Karyawan</label>
        <select class="input" id="lr-emp" bind:value={repEmployee}>
          <option value="">Semua karyawan</option>
          {#each employees as e (e.id)}<option value={e.id}>{e.name}</option>{/each}
        </select>
      </div>
      <div class="flex items-end"><button class="btn btn-outline w-full" disabled={busy}>Tampilkan</button></div>
    </form>
    <div class="table-wrap">
      <table class="table">
        <thead><tr><th>Karyawan</th><th>Sesi</th><th>Durasi kerja</th><th>Jarak tempuh</th><th>Titik</th><th>Kunjungan</th><th>Durasi kunjungan</th></tr></thead>
        <tbody>
          {#each report as r (r.employee_id)}
            <tr>
              <td class="font-medium">{r.employee_name}</td>
              <td>{r.sessions}</td>
              <td>{fmtMinutes(r.duration_min)}</td>
              <td class="font-semibold">{km(r.distance_m)}</td>
              <td>{r.points}</td>
              <td>{r.visits}</td>
              <td>{fmtMinutes(r.visit_minutes)}</td>
            </tr>
          {:else}
            <tr><td colspan="7" class="text-center text-muted">Belum ada data live tracking pada rentang ini.</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
  </div>

  <div class="card card-pad mt-5">
    <p class="card-title">Insentif live tracking (masuk payroll bulanan)</p>
    <p class="mt-1 text-sm text-muted">
      Jarak tempuh (per km) dan jumlah kunjungan klien dihitung per periode payroll sebagai komponen pendapatan
      <code class="kbd">INS</code> saat Hitung payroll. Isi 0 untuk menonaktifkan komponen tersebut.
    </p>
    <form class="mt-4 grid items-end gap-3 md:grid-cols-4" onsubmit={(e) => { e.preventDefault(); saveSettings(); }}>
      <div>
        <label class="label" for="ts-km">Insentif per km (Rp)</label>
        <MoneyInput class="input" id="ts-km" bind:value={settings.incentive_per_km} disabled={!canEdit} />
      </div>
      <div>
        <label class="label" for="ts-visit">Insentif per kunjungan (Rp)</label>
        <MoneyInput class="input" id="ts-visit" bind:value={settings.incentive_per_visit} disabled={!canEdit} />
      </div>
      <div class="text-sm text-muted md:col-span-2">
        Contoh: 10 km × {rp(settings.incentive_per_km)} + 3 kunjungan × {rp(settings.incentive_per_visit)} = <b>{rp(10 * (Number(settings.incentive_per_km) || 0) + 3 * (Number(settings.incentive_per_visit) || 0))}</b>
      </div>
      {#if canEdit}
        <div class="md:col-span-4"><button class="btn btn-primary" disabled={busy}>Simpan pengaturan insentif</button></div>
      {/if}
    </form>
  </div>
{/if}
