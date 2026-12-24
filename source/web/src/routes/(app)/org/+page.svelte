<script lang="ts">
  import { onMount } from 'svelte';
  import { ask, askText, notify } from '#lib/alerts.svelte.ts';
  import { errText } from '#lib/act';
  import { api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import { fmtDate } from '#lib/employee';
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

  const tabs: { id: Tab; icon: string; label: string; noun: string; desc: string }[] = [
    { id: 'branches', icon: 'building-2', label: 'Cabang', noun: 'cabang', desc: 'Lokasi usaha beserta zona waktunya.' },
    { id: 'departments', icon: 'network', label: 'Departemen', noun: 'departemen', desc: 'Struktur unit kerja. WFH mengizinkan presensi di luar radius lokasi.' },
    { id: 'positions', icon: 'briefcase', label: 'Jabatan', noun: 'jabatan', desc: 'Jabatan yang bisa dipilih untuk karyawan dan lowongan.' },
    { id: 'teams', icon: 'users', label: 'Tim / Ruangan', noun: 'tim', desc: 'Kelompok kerja dan ketuanya. Satu karyawan hanya di satu tim.' },
    { id: 'shifts', icon: 'clock', label: 'Shift', noun: 'shift', desc: 'Jam kerja dan hari kerja. Di luar hari kerja tidak dihitung alpa.' },
    { id: 'holidays', icon: 'calendar-off', label: 'Hari Libur', noun: 'hari libur', desc: 'Tanggal libur perusahaan, tidak dihitung sebagai hari kerja.' },
    { id: 'locations', icon: 'map-pin', label: 'Lokasi Presensi', noun: 'lokasi', desc: 'Titik dan radius tempat karyawan boleh melakukan presensi.' }
  ];
  const cur = $derived(tabs.find((t) => t.id === tab)!);
  let teamCount = $state<number | null>(null);
  const counts = $derived<Record<Tab, number | null>>({
    branches: branches.length, departments: departments.length, positions: positions.length, teams: teamCount,
    shifts: shifts.length, holidays: holidays.length, locations: locations.length
  });

  let search = $state('');
  let status = $state(''); // '' | 'active' | 'inactive'
  let year = $state('');
  let adding = $state(false);
  let formError = $state('');
  const modal = (el: HTMLDialogElement) => el.showModal();
  const years = $derived([...new Set(holidays.map((h) => h.date.slice(0, 4)))].sort().reverse());
  function filter<T extends { name: string; code?: string; is_active?: boolean }>(list: T[]): T[] {
    const q = search.trim().toLowerCase();
    return list.filter((x) => (!q || `${x.code ?? ''} ${x.name}`.toLowerCase().includes(q)) && (!status || x.is_active === undefined || x.is_active === (status === 'active')));
  }
  function pick(id: Tab) {
    tab = id;
    search = status = year = '';
  }
  function openAdd() {
    f = { ...blank };
    formError = '';
    adding = true;
  }

  // Isian dialog tambah, dipakai bersama semua jenis data.
  const blank = {
    code: '', name: '', timezone: 'Asia/Jakarta', parent_id: '', department_id: '',
    start_time: '08:00', end_time: '16:00', late_tolerance_minutes: 15, work_days: [1, 2, 3, 4, 5] as number[],
    date: '', latitude: '', longitude: '', radius_m: 100
  };
  let f = $state({ ...blank });

  async function load() {
    loading = true;
    error = '';
    try {
      const [b, d, p, s, h, l, t] = await Promise.all([
        api<{ items: Branch[] }>('/api/v1/branches'),
        api<{ items: Department[] }>('/api/v1/departments'),
        api<{ items: Position[] }>('/api/v1/positions'),
        api<{ items: Shift[] }>('/api/v1/shifts'),
        api<{ items: Holiday[] }>('/api/v1/holidays'),
        api<{ items: Location[] }>('/api/v1/attendance-locations'),
        api<{ items: unknown[] }>('/api/v1/teams')
      ]);
      branches = b.items;
      departments = d.items;
      positions = p.items;
      shifts = s.items;
      holidays = h.items;
      locations = l.items;
      teamCount = t.items.length;
    } catch (err) {
      error = errText(err, 'Gagal memuat data organisasi.');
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
    try {
      const res = await api<Department>(`/api/v1/departments/${d.id}/work-anywhere`, {
        method: 'PUT',
        body: JSON.stringify({ work_anywhere: !d.work_anywhere })
      });
      d.work_anywhere = res.work_anywhere;
    } catch (err) {
      notify('danger', errText(err, 'Gagal mengubah izin WFH.'));
    }
  }

  const toggleDay = (days: number[], d: number) => (days.includes(d) ? days.filter((x) => x !== d) : [...days, d].sort());

  // HR-ATT-15: daftar IP/CIDR jaringan kantor per lokasi; kosong = tidak dicek.
  async function editIPs(l: Location) {
    const raw = await askText(`Jaringan kantor untuk ${l.name}. Pisahkan dengan koma; kosongkan bila tanpa cek IP.`, 'IP / CIDR', { kind: 'info', value: (l.allowed_ips ?? []).join(', '), required: false });
    if (raw === null) return;
    try {
      await api(`/api/v1/attendance-locations/${l.id}/allowed-ips`, {
        method: 'PUT',
        body: JSON.stringify({ allowed_ips: raw.split(',').map((x) => x.trim()).filter(Boolean) })
      });
      await load();
    } catch (err) {
      notify('danger', errText(err, 'Gagal menyimpan IP.'));
    }
  }

  async function setWorkDays(s: Shift, d: number) {
    const next = toggleDay(s.work_days, d);
    if (next.length === 0) return; // minimal satu hari kerja
    try {
      const res = await api<Shift>(`/api/v1/shifts/${s.id}/work-days`, { method: 'PUT', body: JSON.stringify({ work_days: next }) });
      s.work_days = res.work_days;
    } catch (err) {
      notify('danger', errText(err, 'Gagal mengubah hari kerja.'));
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
    try {
      await api(`/api/v1/${path}/${x.id}/active`, { method: 'PUT', body: JSON.stringify({ is_active: !x.is_active }) });
      await load();
    } catch (err) {
      notify('danger', errText(err, 'Gagal mengubah status.'));
    } finally {
      busy = false;
    }
  }

  // Server menolak (HR-ORG-004) bila data masih dipakai; note = akibat yang tidak dicegah server.
  async function remove(path: string, id: string, name: string, note = '') {
    if (!(await ask(`Hapus ${name}? Tidak bisa dibatalkan.${note ? ' ' + note : ''}`, 'danger'))) return;
    busy = true;
    try {
      await api(`/api/v1/${path}/${id}`, { method: 'DELETE' });
      notify('success', `${name} dihapus.`);
      await load();
    } catch (err) {
      notify('danger', errText(err, 'Gagal menghapus data.'));
    } finally {
      busy = false;
    }
  }

  async function create() {
    busy = true;
    formError = '';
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
      notify('success', `${f.name} ditambahkan.`);
      adding = false;
      await load();
    } catch (err) {
      formError = errText(err, 'Gagal menyimpan data.');
    } finally {
      busy = false;
    }
  }
</script>

{#snippet statusCell(x: { is_active: boolean })}
  <td><span class="badge {x.is_active ? 'badge-success' : 'badge-neutral'}">{x.is_active ? 'Aktif' : 'Nonaktif'}</span></td>
{/snippet}

{#snippet actions(path: string, row: { id: string; name: string; is_active: boolean } | null, id: string, name: string, note = '')}
  {#if canEdit}
    <td class="w-px whitespace-nowrap text-right">
      {#if row}<button class="btn btn-ghost" disabled={busy} onclick={() => toggleActive(path, row)}>{row.is_active ? 'Nonaktifkan' : 'Aktifkan'}</button>{/if}
      <button class="btn btn-ghost !text-red-600" disabled={busy} onclick={() => remove(path, id, name, note)}>Hapus</button>
    </td>
  {/if}
{/snippet}

{#snippet empty(cols: number)}
  <tr>
    <td colspan={cols + (canEdit ? 1 : 0)} class="!py-12 text-center text-slate-500">
      {#if loading}Memuat…{:else if search || status || year}Tidak ada {cur.noun} yang cocok.
      {:else}
        <i class="icon-{cur.icon} text-2xl text-slate-300" aria-hidden="true"></i>
        <p class="mt-1">Belum ada {cur.noun}.{#if tab === 'locations'} Presensi diterima dari mana saja.{/if}</p>
      {/if}
    </td>
  </tr>
{/snippet}

{#snippet field(id: string, label: string, key: 'code' | 'name' | 'timezone' | 'date' | 'start_time' | 'end_time', type = 'text', placeholder = '')}
  <div><label class="label" for={id}>{label}</label><input class="input" {id} {type} {placeholder} required={key !== 'timezone'} bind:value={f[key]} /></div>
{/snippet}

{#snippet deptPick(id: string, label: string, key: 'parent_id' | 'department_id')}
  <div>
    <label class="label" for={id}>{label}</label>
    <select class="input" {id} bind:value={f[key]}>
      <option value="">Tidak ada</option>
      {#each departments.filter((x) => x.is_active) as d (d.id)}<option value={d.id}>{d.name}</option>{/each}
    </select>
  </div>
{/snippet}

<h1 class="text-xl font-semibold">Organisasi</h1>
<p class="text-sm text-slate-500">Struktur perusahaan dan aturan kerja yang dipakai data karyawan, presensi, dan payroll.</p>

{#if !canView}
  <p class="mt-6 text-sm text-muted">Peran Anda tidak memiliki izin melihat data organisasi.</p>
{:else}
  <div class="mt-4 grid items-start gap-4 lg:grid-cols-[14rem_minmax(0,1fr)]">
    <nav class="card flex gap-1 overflow-x-auto p-2 lg:flex-col" aria-label="Data organisasi">
      {#each tabs as t (t.id)}
        <button
          class="flex shrink-0 items-center gap-2.5 rounded-lg px-3 py-2 text-left text-sm {tab === t.id ? 'bg-primary-100 font-semibold text-primary-900' : 'text-slate-600 hover:bg-slate-100'}"
          aria-current={tab === t.id ? 'page' : undefined} onclick={() => pick(t.id)}
        >
          <i class="icon-{t.icon} text-base" aria-hidden="true"></i><span class="flex-1 whitespace-nowrap">{t.label}</span>
          <span class="text-xs tabular-nums {tab === t.id ? '' : 'text-slate-400'}">{loading ? '' : (counts[t.id] ?? '')}</span>
        </button>
      {/each}
    </nav>

    {#if tab === 'teams'}
      <TeamsPanel {canEdit} title={cur.label} desc={cur.desc} bind:count={teamCount} />
    {:else}
      <section class="card min-w-0 overflow-hidden">
        <div class="flex flex-wrap items-center justify-between gap-3 px-3 pt-3">
          <div>
            <h2 class="font-semibold">{cur.label}</h2>
            <p class="text-sm text-slate-500">{cur.desc}</p>
          </div>
          {#if canEdit}<button class="btn btn-primary" onclick={openAdd}>Tambah {cur.noun}</button>{/if}
        </div>
        <div class="flex flex-wrap items-center gap-2 border-b border-slate-200 p-3">
          <div class="relative min-w-52 flex-1">
            <i class="icon-search absolute left-2.5 top-1/2 -translate-y-1/2 text-slate-400" aria-hidden="true"></i>
            <input type="search" class="input !pl-8" placeholder="Cari {cur.noun}…" aria-label="Cari {cur.noun}" data-nofl bind:value={search} />
          </div>
          {#if tab === 'holidays'}
            <select class="input !w-auto" aria-label="Saring tahun" bind:value={year}>
              <option value="">Semua tahun</option>
              {#each years as y (y)}<option value={y}>{y}</option>{/each}
            </select>
          {:else}
            <select class="input !w-auto" aria-label="Saring status" bind:value={status}>
              <option value="">Semua status</option><option value="active">Aktif</option><option value="inactive">Nonaktif</option>
            </select>
          {/if}
        </div>

        {#if error}
          <p class="px-4 py-8 text-center text-sm text-danger" role="alert">{error} <button class="btn btn-outline btn-sm ml-2" onclick={load}>Muat ulang</button></p>
        {:else}
          <div class="overflow-x-auto" aria-busy={loading}>
            <table class="table" data-nofilter>
              {#if tab === 'branches'}
                <thead><tr><th>Kode</th><th>Cabang</th><th>Zona waktu</th><th>Status</th>{#if canEdit}<th><span class="sr-only">Aksi</span></th>{/if}</tr></thead>
                <tbody>
                  {#each filter(branches) as b (b.id)}
                    <tr><td class="font-mono text-xs">{b.code}</td><td class="font-medium">{b.name}</td><td>{b.timezone}</td>{@render statusCell(b)}{@render actions('branches', b, b.id, b.name)}</tr>
                  {:else}{@render empty(4)}{/each}
                </tbody>
              {:else if tab === 'departments'}
                <thead><tr><th>Kode</th><th>Departemen</th><th>Induk</th><th>WFH</th><th>Status</th>{#if canEdit}<th><span class="sr-only">Aksi</span></th>{/if}</tr></thead>
                <tbody>
                  {#each filter(departments) as d (d.id)}
                    <tr>
                      <td class="font-mono text-xs">{d.code}</td><td class="font-medium">{d.name}</td><td>{deptName(d.parent_id)}</td>
                      <td><input type="checkbox" checked={d.work_anywhere} disabled={!canEdit} onchange={() => toggleWorkAnywhere(d)} aria-label="WFH {d.name}" /></td>
                      {@render statusCell(d)}{@render actions('departments', d, d.id, d.name)}
                    </tr>
                  {:else}{@render empty(5)}{/each}
                </tbody>
              {:else if tab === 'positions'}
                <thead><tr><th>Kode</th><th>Jabatan</th><th>Departemen</th><th>Status</th>{#if canEdit}<th><span class="sr-only">Aksi</span></th>{/if}</tr></thead>
                <tbody>
                  {#each filter(positions) as p (p.id)}
                    <tr><td class="font-mono text-xs">{p.code}</td><td class="font-medium">{p.name}</td><td>{deptName(p.department_id)}</td>{@render statusCell(p)}{@render actions('positions', p, p.id, p.name)}</tr>
                  {:else}{@render empty(4)}{/each}
                </tbody>
              {:else if tab === 'shifts'}
                <thead><tr><th>Shift</th><th>Jam kerja</th><th>Toleransi</th><th>Hari kerja</th><th>Status</th>{#if canEdit}<th><span class="sr-only">Aksi</span></th>{/if}</tr></thead>
                <tbody>
                  {#each filter(shifts) as s (s.id)}
                    <tr>
                      <td class="font-medium">{s.name}</td><td class="tabular-nums">{s.start_time} – {s.end_time}</td><td>{s.late_tolerance_minutes} menit</td>
                      <td>{@render dayPick(s.work_days, (d) => setWorkDays(s, d), !canEdit, s.name)}</td>
                      {@render statusCell(s)}{@render actions('shifts', s, s.id, s.name)}
                    </tr>
                  {:else}{@render empty(5)}{/each}
                </tbody>
              {:else if tab === 'holidays'}
                <thead><tr><th>Tanggal</th><th>Hari</th><th>Hari libur</th>{#if canEdit}<th><span class="sr-only">Aksi</span></th>{/if}</tr></thead>
                <tbody>
                  {#each filter(holidays).filter((h) => h.date.startsWith(year)) as h (h.id)}
                    <tr>
                      <td class="tabular-nums">{fmtDate(h.date)}</td><td class="text-slate-500">{new Date(h.date).toLocaleDateString('id-ID', { weekday: 'long' })}</td><td class="font-medium">{h.name}</td>
                      {@render actions('holidays', null, h.id, `${h.name} (${h.date})`, 'Tanggal ini kembali dihitung hari kerja; hitung ulang payroll draft bulan itu bila ada.')}
                    </tr>
                  {:else}{@render empty(3)}{/each}
                </tbody>
              {:else}
                <thead><tr><th>Lokasi</th><th>Radius</th><th title="Presensi hanya diterima dari IP/CIDR ini (opsional)">Jaringan kantor</th><th>Status</th>{#if canEdit}<th><span class="sr-only">Aksi</span></th>{/if}</tr></thead>
                <tbody>
                  {#each filter(locations) as l (l.id)}
                    <tr>
                      <td><p class="font-medium">{l.name}</p><p class="font-mono text-xs text-slate-500">{l.latitude}, {l.longitude}</p></td>
                      <td>{l.radius_m} m</td>
                      <td>
                        <span class={l.allowed_ips?.length ? 'font-mono text-xs' : 'text-slate-500'}>{l.allowed_ips?.length ? l.allowed_ips.join(', ') : 'Tidak dicek'}</span>
                        {#if canEdit}<button class="btn btn-ghost" onclick={() => editIPs(l)}>Ubah jaringan</button>{/if}
                      </td>
                      {@render statusCell(l)}
                      {@render actions('attendance-locations', l, l.id, l.name, l.is_active && locations.filter((x) => x.is_active).length === 1 ? 'Ini lokasi aktif terakhir: setelah dihapus, presensi diterima dari mana saja.' : '')}
                    </tr>
                  {:else}{@render empty(4)}{/each}
                </tbody>
              {/if}
            </table>
          </div>
        {/if}
      </section>
    {/if}
  </div>
{/if}

{#snippet dayPick(days: number[], toggle: (d: number) => void, disabled: boolean, name: string)}
  <div class="flex gap-1" role="group" aria-label="Hari kerja {name}">
    {#each DAYS as label, i (label)}
      {@const on = days.includes(i + 1)}
      <button type="button" data-noicon aria-pressed={on} disabled={disabled || (on && days.length === 1)} onclick={() => toggle(i + 1)}
        class="rounded-md px-1.5 py-1 text-xs font-medium disabled:cursor-not-allowed {on ? 'bg-primary-100 text-primary-900' : 'bg-slate-100 text-slate-400'}">{label}</button>
    {/each}
  </div>
{/snippet}

{#if adding}
  <dialog {@attach modal} aria-labelledby="org-add" class="m-auto w-[min(94vw,32rem)] rounded-2xl border border-slate-200 bg-white p-0 text-slate-800 shadow-2xl backdrop:bg-slate-950/40" onclose={() => (adding = false)}>
    <form class="space-y-4 p-5" onsubmit={(e) => { e.preventDefault(); create(); }}>
      <h2 id="org-add" class="font-semibold">Tambah {cur.noun}</h2>
      {#if formError}<p class="rounded-xl border border-danger/40 bg-danger-soft px-4 py-2 text-sm text-danger" role="alert">{formError}</p>{/if}
      <div class="grid gap-3 sm:grid-cols-2">
        {#if tab === 'branches'}
          {@render field('o-code', 'Kode', 'code')}
          {@render field('o-name', 'Nama cabang', 'name')}
          {@render field('o-tz', 'Zona waktu', 'timezone')}
        {:else if tab === 'departments'}
          {@render field('o-code', 'Kode', 'code')}
          {@render field('o-name', 'Nama departemen', 'name')}
          {@render deptPick('o-parent', 'Induk departemen', 'parent_id')}
        {:else if tab === 'positions'}
          {@render field('o-code', 'Kode', 'code')}
          {@render field('o-name', 'Nama jabatan', 'name')}
          {@render deptPick('o-dept', 'Departemen', 'department_id')}
        {:else if tab === 'shifts'}
          {@render field('o-name', 'Nama shift', 'name', 'text', 'Reguler')}
          <div><label class="label" for="o-tol">Toleransi telat (menit)</label><input class="input" id="o-tol" type="number" min="0" bind:value={f.late_tolerance_minutes} /></div>
          {@render field('o-start', 'Jam masuk', 'start_time', 'time')}
          {@render field('o-end', 'Jam pulang', 'end_time', 'time')}
          <div class="sm:col-span-2"><p class="mb-1.5 text-sm text-slate-600">Hari kerja</p>{@render dayPick(f.work_days, (d) => (f.work_days = toggleDay(f.work_days, d)), false, 'shift baru')}</div>
        {:else if tab === 'holidays'}
          {@render field('o-date', 'Tanggal', 'date', 'date')}
          {@render field('o-name', 'Nama hari libur', 'name')}
        {:else}
          {@render field('o-name', 'Nama lokasi', 'name', 'text', 'Kantor Pusat')}
          <div><label class="label" for="o-rad">Radius (meter)</label><input class="input" id="o-rad" type="number" min="1" bind:value={f.radius_m} /></div>
          <div><label class="label" for="o-lat">Latitude</label><input class="input" id="o-lat" type="number" step="any" placeholder="-7.0051" required bind:value={f.latitude} /></div>
          <div><label class="label" for="o-lng">Longitude</label><input class="input" id="o-lng" type="number" step="any" placeholder="110.4381" required bind:value={f.longitude} /></div>
        {/if}
      </div>
      <div class="flex justify-end gap-2">
        <button type="button" class="btn btn-outline" onclick={() => (adding = false)}>Batal</button>
        <button class="btn btn-primary" disabled={busy}>Simpan</button>
      </div>
    </form>
  </dialog>
{/if}
