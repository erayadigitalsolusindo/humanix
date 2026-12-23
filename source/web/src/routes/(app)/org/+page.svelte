<script lang="ts">
  import { onMount } from 'svelte';
  import { ask, askText } from '#lib/alerts.svelte.ts';
  import { ApiError, api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import Icon from '#lib/Icon.svelte';
  import TeamsPanel from '#lib/TeamsPanel.svelte';

  type Branch = { id: string; code: string; name: string; timezone: string; is_active: boolean };
  type Department = { id: string; code: string; name: string; parent_id: string | null; work_anywhere: boolean; is_active: boolean };
  type Position = { id: string; code: string; name: string; department_id: string | null; is_active: boolean };
  type Shift = { id: string; name: string; start_time: string; end_time: string; late_tolerance_minutes: number; work_days: number[]; is_active: boolean };
  // Hari kerja ISO: 1=Senin .. 7=Minggu.
  const DAYS = ['Sen', 'Sel', 'Rab', 'Kam', 'Jum', 'Sab', 'Min'];
  type Holiday = { id: string; date: string; name: string };
  type Location = { id: string; name: string; latitude: number; longitude: number; radius_m: number; allowed_ips?: string[]; is_active: boolean };

  type Tab = 'branches' | 'departments' | 'positions' | 'shifts' | 'holidays' | 'locations' | 'teams';

  let tab = $state<Tab>('branches');
  let branches = $state<Branch[]>([]);
  let departments = $state<Department[]>([]);
  let positions = $state<Position[]>([]);
  let shifts = $state<Shift[]>([]);
  let holidays = $state<Holiday[]>([]);
  let locations = $state<Location[]>([]);
  let error = $state('');
  let busy = $state(false);
  let loading = $state(true);

  const canEdit = $derived(auth.can('organization', 'edit'));
  const canView = $derived(auth.can('organization', 'view'));

  const tabs: { id: Tab; label: string }[] = [
    { id: 'branches', label: 'Cabang' },
    { id: 'departments', label: 'Departemen' },
    { id: 'positions', label: 'Jabatan' },
    { id: 'shifts', label: 'Shift' },
    { id: 'holidays', label: 'Hari Libur' },
    { id: 'locations', label: 'Lokasi Presensi' },
    { id: 'teams', label: 'Tim / Ruangan' }
  ];

  // Form field tunggal per tab (sederhana, muat layar).
  let f = $state({
    code: '', name: '', timezone: 'Asia/Jakarta', parent_id: '', department_id: '',
    start_time: '08:00', end_time: '16:00', late_tolerance_minutes: 15, work_days: [1, 2, 3, 4, 5] as number[],
    date: '', latitude: '', longitude: '', radius_m: 100
  });

  async function load() {
    loading = true;
    error = '';
    try {
      const [b, d, p, s, h, l] = await Promise.all([
        api<{ items: Branch[] }>('/api/v1/branches'),
        api<{ items: Department[] }>('/api/v1/departments'),
        api<{ items: Position[] }>('/api/v1/positions'),
        api<{ items: Shift[] }>('/api/v1/shifts'),
        api<{ items: Holiday[] }>('/api/v1/holidays'),
        api<{ items: Location[] }>('/api/v1/attendance-locations')
      ]);
      branches = b.items;
      departments = d.items;
      positions = p.items;
      shifts = s.items;
      holidays = h.items;
      locations = l.items;
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal memuat data organisasi.';
    } finally {
      loading = false;
    }
  }

  onMount(() => {
    if (canView) load();
    else loading = false;
  });

  // WFH: seluruh karyawan departemen boleh presensi di luar radius lokasi.
  async function toggleWorkAnywhere(d: Department) {
    error = '';
    try {
      const res = await api<Department>(`/api/v1/departments/${d.id}/work-anywhere`, {
        method: 'PUT',
        body: JSON.stringify({ work_anywhere: !d.work_anywhere })
      });
      d.work_anywhere = res.work_anywhere;
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal mengubah izin WFH.';
    }
  }

  const toggleDay = (days: number[], d: number) => (days.includes(d) ? days.filter((x) => x !== d) : [...days, d].sort());

  // HR-ATT-15: daftar IP/CIDR jaringan kantor per lokasi; kosong = tidak dicek.
  async function editIPs(l: Location) {
    const raw = await askText(`Jaringan kantor untuk ${l.name}. Pisahkan dengan koma; kosongkan bila tanpa cek IP.`, 'IP / CIDR', { kind: 'info', value: (l.allowed_ips ?? []).join(', '), required: false });
    if (raw === null) return;
    error = '';
    try {
      await api(`/api/v1/attendance-locations/${l.id}/allowed-ips`, {
        method: 'PUT',
        body: JSON.stringify({ allowed_ips: raw.split(',').map((x) => x.trim()).filter(Boolean) })
      });
      await load();
    } catch (err) {
      error = err instanceof ApiError ? err.message + (err.details?.fields ? ' ' + Object.values(err.details.fields as Record<string, string>).join('; ') : '') : 'Gagal menyimpan IP.';
    }
  }

  async function setWorkDays(s: Shift, d: number) {
    const next = toggleDay(s.work_days, d);
    if (next.length === 0) return; // minimal satu hari kerja
    error = '';
    try {
      const res = await api<Shift>(`/api/v1/shifts/${s.id}/work-days`, { method: 'PUT', body: JSON.stringify({ work_days: next }) });
      s.work_days = res.work_days;
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal mengubah hari kerja.';
    }
  }

  function deptName(id: string | null): string {
    return id ? (departments.find((d) => d.id === id)?.name ?? '—') : '—';
  }

  // Nonaktif = tidak bisa dipilih lagi; riwayat tetap. Server menolak bila masih dipakai karyawan aktif.
  async function toggleActive(path: string, x: { id: string; name: string; is_active: boolean }) {
    const last = path === 'attendance-locations' && x.is_active && locations.filter((l) => l.is_active).length === 1;
    if (last && !(await ask(`Nonaktifkan ${x.name}? Ini lokasi aktif terakhir: setelah itu presensi diterima dari mana saja.`, 'danger'))) return;
    busy = true;
    error = '';
    try {
      await api(`/api/v1/${path}/${x.id}/active`, { method: 'PUT', body: JSON.stringify({ is_active: !x.is_active }) });
      await load();
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal mengubah status.';
    } finally {
      busy = false;
    }
  }

  // Server menolak (HR-ORG-004) bila data masih dipakai; note = akibat yang tidak dicegah server.
  async function remove(path: string, id: string, name: string, note = '') {
    if (!(await ask(`Hapus ${name}? Tidak bisa dibatalkan.${note ? ' ' + note : ''}`, 'danger'))) return;
    busy = true;
    error = '';
    try {
      await api(`/api/v1/${path}/${id}`, { method: 'DELETE' });
      if (f.parent_id === id) f.parent_id = '';
      if (f.department_id === id) f.department_id = '';
      await load();
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal menghapus data.';
    } finally {
      busy = false;
    }
  }

  async function create() {
    busy = true;
    error = '';
    try {
      if (tab === 'branches') {
        await api('/api/v1/branches', { method: 'POST', body: JSON.stringify({ code: f.code, name: f.name, timezone: f.timezone }) });
      } else if (tab === 'departments') {
        await api('/api/v1/departments', { method: 'POST', body: JSON.stringify({ code: f.code, name: f.name, parent_id: f.parent_id || null }) });
      } else if (tab === 'positions') {
        await api('/api/v1/positions', { method: 'POST', body: JSON.stringify({ code: f.code, name: f.name, department_id: f.department_id || null }) });
      } else if (tab === 'shifts') {
        await api('/api/v1/shifts', {
          method: 'POST',
          body: JSON.stringify({
            name: f.name,
            start_time: f.start_time,
            end_time: f.end_time,
            late_tolerance_minutes: Number(f.late_tolerance_minutes) || 0,
            work_days: f.work_days
          })
        });
      } else if (tab === 'holidays') {
        await api('/api/v1/holidays', { method: 'POST', body: JSON.stringify({ date: f.date, name: f.name }) });
      } else {
        await api('/api/v1/attendance-locations', {
          method: 'POST',
          body: JSON.stringify({
            name: f.name,
            latitude: Number(f.latitude),
            longitude: Number(f.longitude),
            radius_m: Number(f.radius_m) || 100
          })
        });
      }
      f = { ...f, code: '', name: '', date: '', latitude: '', longitude: '' };
      await load();
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal menyimpan data.';
      if (err instanceof ApiError && err.details?.fields) {
        error += ' ' + Object.entries(err.details.fields as Record<string, string>).map(([k, v]) => `${k}: ${v}`).join('; ');
      }
    } finally {
      busy = false;
    }
  }
</script>

{#snippet badge(x: { is_active: boolean })}{#if !x.is_active} <span class="badge badge-neutral">Nonaktif</span>{/if}{/snippet}

{#snippet del(path: string, id: string, name: string, note = '', row: { id: string; name: string; is_active: boolean } | null = null)}
  {#if canEdit}<td class="whitespace-nowrap text-right">{#if row}<button class="btn btn-ghost px-2 py-1 text-xs" disabled={busy} onclick={() => toggleActive(path, row)}>{row.is_active ? 'Nonaktifkan' : 'Aktifkan'}</button> {/if}<button class="btn btn-ghost px-2 py-1 text-xs text-danger" disabled={busy} onclick={() => remove(path, id, name, note)} aria-label="Hapus {name}">Hapus</button></td>{/if}
{/snippet}

<div class="flex flex-wrap items-end justify-between gap-4">
  <div>
    <h1 class="text-2xl font-semibold">Organisasi</h1>
    <p class="mt-1 text-sm text-muted">Cabang, departemen, jabatan, shift kerja, hari libur, lokasi presensi (geofence), dan tim/ruangan beserta ketuanya.</p>
  </div>
</div>

{#if error}<p class="mt-4 rounded-xl border border-danger/40 bg-danger-soft px-4 py-3 text-sm text-danger">{error}</p>{/if}

<div class="mt-5 tabs-bar">
  {#each tabs as t (t.id)}
    <button class="tab {tab === t.id ? 'active' : ''}" onclick={() => (tab = t.id)}>{t.label}</button>
  {/each}
</div>


{#if tab === 'teams'}
  {#if canView}<TeamsPanel {canEdit} />{:else}<p class="mt-6 text-sm text-muted">Peran Anda tidak memiliki izin melihat data organisasi.</p>{/if}
{:else if canEdit}
  <form class="card card-pad mt-4 grid gap-3 md:grid-cols-4" onsubmit={(e) => { e.preventDefault(); create(); }}>
    {#if tab === 'branches'}
      <div><label class="label" for="o-code">Kode</label><input class="input" id="o-code" bind:value={f.code} required /></div>
      <div><label class="label" for="o-name">Nama cabang</label><input class="input" id="o-name" bind:value={f.name} required /></div>
      <div><label class="label" for="o-tz">Zona waktu</label><input class="input" id="o-tz" bind:value={f.timezone} /></div>
      <div class="flex items-end"><button class="btn btn-primary w-full" disabled={busy}><Icon name="plus" /> Tambah cabang</button></div>
    {:else if tab === 'departments'}
      <div><label class="label" for="o-code">Kode</label><input class="input" id="o-code" bind:value={f.code} required /></div>
      <div><label class="label" for="o-name">Nama departemen</label><input class="input" id="o-name" bind:value={f.name} required /></div>
      <div>
        <label class="label" for="o-parent">Induk departemen</label>
        <select class="input" id="o-parent" bind:value={f.parent_id}>
          <option value="">Pilih…</option>
          {#each departments.filter((x) => x.is_active) as d (d.id)}<option value={d.id}>{d.name}</option>{/each}
        </select>
      </div>
      <div class="flex items-end"><button class="btn btn-primary w-full" disabled={busy}><Icon name="plus" /> Tambah departemen</button></div>
    {:else if tab === 'positions'}
      <div><label class="label" for="o-code">Kode</label><input class="input" id="o-code" bind:value={f.code} required /></div>
      <div><label class="label" for="o-name">Nama jabatan</label><input class="input" id="o-name" bind:value={f.name} required /></div>
      <div>
        <label class="label" for="o-dept">Departemen</label>
        <select class="input" id="o-dept" bind:value={f.department_id}>
          <option value="">Pilih…</option>
          {#each departments.filter((x) => x.is_active) as d (d.id)}<option value={d.id}>{d.name}</option>{/each}
        </select>
      </div>
      <div class="flex items-end"><button class="btn btn-primary w-full" disabled={busy}><Icon name="plus" /> Tambah jabatan</button></div>
    {:else if tab === 'shifts'}
      <div><label class="label" for="o-name">Nama shift</label><input class="input" id="o-name" bind:value={f.name} placeholder="Reguler" required /></div>
      <div><label class="label" for="o-start">Jam masuk</label><input class="input" id="o-start" type="time" bind:value={f.start_time} required /></div>
      <div><label class="label" for="o-end">Jam pulang</label><input class="input" id="o-end" type="time" bind:value={f.end_time} required /></div>
      <div class="flex items-end gap-2">
        <div class="flex-1"><label class="label" for="o-tol">Toleransi (menit)</label><input class="input" id="o-tol" type="number" min="0" bind:value={f.late_tolerance_minutes} /></div>
        <button class="btn btn-primary" disabled={busy || f.work_days.length === 0}>Tambah</button>
      </div>
      <fieldset class="md:col-span-4">
        <legend class="label">Hari kerja</legend>
        <div class="flex flex-wrap gap-3">
          {#each DAYS as label, i (label)}
            <label class="flex items-center gap-1 text-sm"><input type="checkbox" checked={f.work_days.includes(i + 1)} onchange={() => (f.work_days = toggleDay(f.work_days, i + 1))} /> {label}</label>
          {/each}
        </div>
      </fieldset>
    {:else if tab === 'holidays'}
      <div><label class="label" for="o-date">Tanggal</label><input class="input" id="o-date" type="date" bind:value={f.date} required /></div>
      <div class="md:col-span-2"><label class="label" for="o-name">Nama hari libur</label><input class="input" id="o-name" bind:value={f.name} required /></div>
      <div class="flex items-end"><button class="btn btn-primary w-full" disabled={busy}><Icon name="plus" /> Tambah libur</button></div>
    {:else}
      <div><label class="label" for="o-name">Nama lokasi</label><input class="input" id="o-name" bind:value={f.name} placeholder="Kantor Pusat" required /></div>
      <div><label class="label" for="o-lat">Latitude</label><input class="input" id="o-lat" type="number" step="any" bind:value={f.latitude} placeholder="-7.0051" required /></div>
      <div><label class="label" for="o-lng">Longitude</label><input class="input" id="o-lng" type="number" step="any" bind:value={f.longitude} placeholder="110.4381" required /></div>
      <div class="flex items-end gap-2">
        <div class="flex-1"><label class="label" for="o-rad">Radius (m)</label><input class="input" id="o-rad" type="number" min="1" bind:value={f.radius_m} /></div>
        <button class="btn btn-primary" disabled={busy}>Tambah</button>
      </div>
    {/if}
  </form>
{/if}

{#if tab === 'teams'}
  <!-- tim dirender TeamsPanel -->
{:else if loading}
  <p class="mt-6 text-sm text-muted">Memuat…</p>
{:else if !canView}
  <p class="mt-6 text-sm text-muted">Peran Anda tidak memiliki izin melihat data organisasi.</p>
{:else}
  <div class="table-wrap mt-4">
    {#if tab === 'branches'}
      <table class="table">
        <thead><tr><th>Kode</th><th>Nama</th><th>Zona waktu</th>{#if canEdit}<th></th>{/if}</tr></thead>
        <tbody>
          {#each branches as b (b.id)}<tr><td class="font-mono text-xs">{b.code}</td><td>{b.name}{@render badge(b)}</td><td>{b.timezone}</td>{@render del('branches', b.id, b.name, '', b)}</tr>{:else}<tr><td colspan="4" class="text-center text-muted">Belum ada cabang.</td></tr>{/each}
        </tbody>
      </table>
    {:else if tab === 'departments'}
      <table class="table">
        <thead><tr><th>Kode</th><th>Nama</th><th>Induk</th><th title="Seluruh karyawan departemen boleh presensi di luar radius lokasi">WFH</th>{#if canEdit}<th></th>{/if}</tr></thead>
        <tbody>
          {#each departments as d (d.id)}<tr><td class="font-mono text-xs">{d.code}</td><td>{d.name}{@render badge(d)}</td><td>{deptName(d.parent_id)}</td><td><input type="checkbox" checked={d.work_anywhere} disabled={!canEdit} onchange={() => toggleWorkAnywhere(d)} aria-label="WFH {d.name}" /></td>{@render del('departments', d.id, d.name, '', d)}</tr>{:else}<tr><td colspan="5" class="text-center text-muted">Belum ada departemen.</td></tr>{/each}
        </tbody>
      </table>
    {:else if tab === 'positions'}
      <table class="table">
        <thead><tr><th>Kode</th><th>Nama</th><th>Departemen</th>{#if canEdit}<th></th>{/if}</tr></thead>
        <tbody>
          {#each positions as p (p.id)}<tr><td class="font-mono text-xs">{p.code}</td><td>{p.name}{@render badge(p)}</td><td>{deptName(p.department_id)}</td>{@render del('positions', p.id, p.name, '', p)}</tr>{:else}<tr><td colspan="4" class="text-center text-muted">Belum ada jabatan.</td></tr>{/each}
        </tbody>
      </table>
    {:else if tab === 'shifts'}
      <table class="table">
        <thead><tr><th>Nama</th><th>Masuk</th><th>Pulang</th><th>Toleransi terlambat</th><th title="Hari di luar hari kerja = libur di kalender ESS dan tidak dihitung alpa">Hari kerja</th>{#if canEdit}<th></th>{/if}</tr></thead>
        <tbody>
          {#each shifts as s (s.id)}<tr><td class="font-medium">{s.name}{@render badge(s)}</td><td>{s.start_time}</td><td>{s.end_time}</td><td>{s.late_tolerance_minutes} menit</td><td><div class="flex flex-wrap gap-2">{#each DAYS as label, i (label)}<label class="flex items-center gap-1 text-xs"><input type="checkbox" checked={s.work_days.includes(i + 1)} disabled={!canEdit || (s.work_days.length === 1 && s.work_days.includes(i + 1))} onchange={() => setWorkDays(s, i + 1)} aria-label="{label} hari kerja {s.name}" />{label}</label>{/each}</div></td>{@render del('shifts', s.id, s.name, '', s)}</tr>{:else}<tr><td colspan="6" class="text-center text-muted">Belum ada shift.</td></tr>{/each}
        </tbody>
      </table>
    {:else if tab === 'holidays'}
      <table class="table">
        <thead><tr><th>Tanggal</th><th>Nama</th>{#if canEdit}<th></th>{/if}</tr></thead>
        <tbody>
          {#each holidays as h (h.id)}<tr><td>{h.date}</td><td>{h.name}</td>{@render del('holidays', h.id, `${h.name} (${h.date})`, 'Tanggal ini kembali dihitung hari kerja; hitung ulang payroll draft bulan itu bila ada.')}</tr>{:else}<tr><td colspan="3" class="text-center text-muted">Belum ada hari libur.</td></tr>{/each}
        </tbody>
      </table>
    {:else}
      <table class="table">
        <thead><tr><th>Nama</th><th>Latitude</th><th>Longitude</th><th>Radius</th><th title="Presensi hanya diterima dari IP/CIDR ini (opsional)">IP kantor</th>{#if canEdit}<th></th>{/if}</tr></thead>
        <tbody>
          {#each locations as l (l.id)}<tr><td class="font-medium">{l.name}{@render badge(l)}</td><td>{l.latitude}</td><td>{l.longitude}</td><td>{l.radius_m} m</td><td><span class="text-xs">{l.allowed_ips?.length ? l.allowed_ips.join(', ') : 'Tidak dicek'}</span>{#if canEdit} <button class="btn btn-ghost px-2 py-1 text-xs" onclick={() => editIPs(l)}>Ubah</button>{/if}</td>{@render del('attendance-locations', l.id, l.name, l.is_active && locations.filter((x) => x.is_active).length === 1 ? 'Ini lokasi aktif terakhir: setelah dihapus, presensi diterima dari mana saja.' : '', l)}</tr>{:else}<tr><td colspan="6" class="text-center text-muted">Belum ada lokasi presensi (geofence nonaktif).</td></tr>{/each}
        </tbody>
      </table>
    {/if}
  </div>
{/if}
