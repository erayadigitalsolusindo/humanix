<script lang="ts">
  import { onMount } from 'svelte';
  import { ApiError, api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import Icon from '#lib/Icon.svelte';

  type Employee = {
    id: string;
    employee_no: string;
    name: string;
    email?: string;
    department_id: string | null;
    position_id: string | null;
    shift_id: string | null;
    employment_status: string;
    join_date: string;
    status: string;
  };
  type Item = { id: string; name: string; code?: string };
  type ImportReport = { total: number; valid: number; imported: number; errors: { row: number; fields: string[] }[] };

  let items = $state<Employee[]>([]);
  let total = $state(0);
  let departments = $state<Item[]>([]);
  let positions = $state<Item[]>([]);
  let shifts = $state<Item[]>([]);
  let search = $state('');
  let loading = $state(true);
  let error = $state('');
  let showForm = $state(false);
  let busy = $state(false);
  let message = $state('');

  let form = $state({
    employee_no: '',
    name: '',
    email: '',
    phone: '',
    nik: '',
    department_id: '',
    position_id: '',
    shift_id: '',
    employment_status: 'permanent',
    join_date: new Date().toISOString().slice(0, 10),
    ptkp_status: ''
  });

  let csv = $state('');
  let report = $state<ImportReport | null>(null);
  let showImport = $state(false);

  const canCreate = $derived(auth.can('employees', 'create'));

  async function load() {
    loading = true;
    error = '';
    try {
      const q = search.trim() ? `?search=${encodeURIComponent(search.trim())}` : '';
      const res = await api<{ items: Employee[]; total: number }>(`/api/v1/employees${q}`);
      items = res.items;
      total = res.total;
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal memuat karyawan.';
    } finally {
      loading = false;
    }
  }

  onMount(async () => {
    await load();
    if (auth.can('organization', 'view')) {
      try {
        const [d, p, s] = await Promise.all([
          api<{ items: Item[] }>('/api/v1/departments'),
          api<{ items: Item[] }>('/api/v1/positions'),
          api<{ items: Item[] }>('/api/v1/shifts')
        ]);
        departments = d.items;
        positions = p.items;
        shifts = s.items;
      } catch {
        /* daftar referensi opsional untuk form */
      }
    }
  });

  function nameOf(list: Item[], id: string | null): string {
    return list.find((x) => x.id === id)?.name ?? '—';
  }

  async function createEmployee() {
    busy = true;
    error = '';
    message = '';
    try {
      await api('/api/v1/employees', {
        method: 'POST',
        body: JSON.stringify({
          ...form,
          department_id: form.department_id || null,
          position_id: form.position_id || null,
          shift_id: form.shift_id || null
        })
      });
      message = 'Karyawan ditambahkan.';
      showForm = false;
      form = { ...form, employee_no: '', name: '', email: '', phone: '', nik: '' };
      await load();
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal menambah karyawan.';
      if (err instanceof ApiError && err.details?.fields) {
        error += ' ' + Object.entries(err.details.fields as Record<string, string>).map(([k, v]) => `${k}: ${v}`).join('; ');
      }
    } finally {
      busy = false;
    }
  }

  async function runImport(dryRun: boolean) {
    busy = true;
    error = '';
    report = null;
    try {
      report = await api<ImportReport>('/api/v1/employees/import', {
        method: 'POST',
        body: JSON.stringify({ csv, dry_run: dryRun })
      });
      if (!dryRun) await load();
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal memproses CSV.';
      if (err instanceof ApiError && err.details?.fields) {
        error += ' ' + Object.entries(err.details.fields as Record<string, string>).map(([k, v]) => `${k}: ${v}`).join('; ');
      }
    } finally {
      busy = false;
    }
  }

  function submitSearch(e: SubmitEvent) {
    e.preventDefault();
    load();
  }
</script>

<div class="flex flex-wrap items-end justify-between gap-4">
  <div>
    <p class="text-xs font-semibold text-muted">Kepegawaian / Karyawan</p>
    <h1 class="mt-1 text-2xl font-extrabold tracking-tight">Karyawan</h1>
    <p class="mt-1 text-sm text-muted">{total} karyawan terdaftar di perusahaan aktif.</p>
  </div>
  {#if canCreate}
    <div class="flex items-center gap-2">
      <button class="btn btn-outline" onclick={() => (showImport = !showImport)}><Icon name="upload" /> Impor CSV</button>
      <button class="btn btn-primary" onclick={() => (showForm = !showForm)}><Icon name="plus" /> Tambah karyawan</button>
    </div>
  {/if}
</div>

<form class="mt-5 flex max-w-md items-center gap-2" onsubmit={submitSearch}>
  <div class="relative flex-1">
    <Icon name="search" class="absolute top-1/2 left-3 -translate-y-1/2 text-muted" />
    <input class="input py-2 pl-10" placeholder="Cari nama, nomor karyawan, email, NIK…" bind:value={search} />
  </div>
  <button class="btn btn-outline" type="submit">Cari</button>
</form>

{#if message}<p class="mt-4 text-sm text-success">{message}</p>{/if}
{#if error}<p class="mt-4 rounded-xl border border-danger/40 bg-danger-soft px-4 py-3 text-sm text-danger">{error}</p>{/if}

{#if showForm && canCreate}
  <div class="card card-pad mt-5">
    <p class="card-title">Tambah karyawan</p>
    <form class="mt-4 grid gap-4 md:grid-cols-3" onsubmit={(e) => { e.preventDefault(); createEmployee(); }}>
      <div><label class="label" for="e-no">Nomor karyawan</label><input class="input" id="e-no" bind:value={form.employee_no} required /></div>
      <div><label class="label" for="e-name">Nama lengkap</label><input class="input" id="e-name" bind:value={form.name} required /></div>
      <div><label class="label" for="e-email">Email</label><input class="input" id="e-email" type="email" bind:value={form.email} /></div>
      <div><label class="label" for="e-nik">NIK</label><input class="input" id="e-nik" bind:value={form.nik} /></div>
      <div><label class="label" for="e-phone">Telepon</label><input class="input" id="e-phone" bind:value={form.phone} /></div>
      <div><label class="label" for="e-ptkp">Status PTKP</label><input class="input" id="e-ptkp" placeholder="TK/0" bind:value={form.ptkp_status} /></div>
      <div>
        <label class="label" for="e-dept">Departemen</label>
        <select class="input" id="e-dept" bind:value={form.department_id}>
          <option value="">—</option>
          {#each departments as d (d.id)}<option value={d.id}>{d.name}</option>{/each}
        </select>
      </div>
      <div>
        <label class="label" for="e-pos">Jabatan</label>
        <select class="input" id="e-pos" bind:value={form.position_id}>
          <option value="">—</option>
          {#each positions as p (p.id)}<option value={p.id}>{p.name}</option>{/each}
        </select>
      </div>
      <div>
        <label class="label" for="e-shift">Shift</label>
        <select class="input" id="e-shift" bind:value={form.shift_id}>
          <option value="">—</option>
          {#each shifts as s (s.id)}<option value={s.id}>{s.name}</option>{/each}
        </select>
      </div>
      <div>
        <label class="label" for="e-status">Status kepegawaian</label>
        <select class="input" id="e-status" bind:value={form.employment_status}>
          <option value="permanent">Tetap</option>
          <option value="contract">Kontrak</option>
          <option value="intern">Magang</option>
          <option value="daily">Harian</option>
        </select>
      </div>
      <div><label class="label" for="e-join">Tanggal bergabung</label><input class="input" id="e-join" type="date" bind:value={form.join_date} /></div>
      <div class="flex items-end"><button class="btn btn-primary w-full" type="submit" disabled={busy}>{busy ? 'Menyimpan…' : 'Simpan'}</button></div>
    </form>
  </div>
{/if}

{#if showImport && canCreate}
  <div class="card card-pad mt-5">
    <p class="card-title">Impor karyawan dari CSV</p>
    <p class="mt-1 text-sm text-muted">
      Kolom wajib: <code class="kbd">employee_no</code>, <code class="kbd">name</code>. Kolom opsional: email, phone, nik, department_code, position_code, branch_code, shift_name, employment_status, join_date, ptkp_status.
    </p>
    <textarea class="input mt-3 h-40 font-mono text-xs" placeholder="employee_no,name,email,department_code,shift_name&#10;E001,Budi,budi@contoh.id,FARM,Reguler" bind:value={csv}></textarea>
    <div class="mt-3 flex flex-wrap gap-2">
      <button class="btn btn-outline" onclick={() => runImport(true)} disabled={busy || !csv.trim()}>Pratinjau</button>
      <button class="btn btn-primary" onclick={() => runImport(false)} disabled={busy || !csv.trim()}>Impor</button>
    </div>
    {#if report}
      <div class="mt-4 rounded-xl border border-line bg-surface-2 p-4 text-sm">
        <p>Total baris: <b>{report.total}</b> · valid: <b>{report.valid}</b> · tersimpan: <b>{report.imported}</b></p>
        {#if report.errors.length > 0}
          <p class="mt-2 font-semibold text-danger">Galat per baris:</p>
          <ul class="mt-1 space-y-1 text-danger">
            {#each report.errors as er (er.row)}
              <li>Baris {er.row}: {er.fields.join(', ')}</li>
            {/each}
          </ul>
        {/if}
      </div>
    {/if}
  </div>
{/if}

{#if loading}
  <p class="mt-6 text-sm text-muted">Memuat…</p>
{:else}
  <div class="table-wrap mt-5">
    <table class="table">
      <thead>
        <tr><th>Nomor</th><th>Nama</th><th>Departemen</th><th>Jabatan</th><th>Shift</th><th>Bergabung</th><th>Status</th></tr>
      </thead>
      <tbody>
        {#each items as emp (emp.id)}
          <tr>
            <td class="font-mono text-xs">{emp.employee_no}</td>
            <td>
              <p class="font-medium">{emp.name}</p>
              <p class="text-xs text-muted">{emp.email ?? '—'}</p>
            </td>
            <td>{nameOf(departments, emp.department_id)}</td>
            <td>{nameOf(positions, emp.position_id)}</td>
            <td>{nameOf(shifts, emp.shift_id)}</td>
            <td>{emp.join_date}</td>
            <td>
              <span class="badge {emp.status === 'active' ? 'badge-success' : 'badge-neutral'}">{emp.status === 'active' ? 'Aktif' : 'Nonaktif'}</span>
            </td>
          </tr>
        {:else}
          <tr><td colspan="7" class="text-center text-muted">Belum ada karyawan.</td></tr>
        {/each}
      </tbody>
    </table>
  </div>
{/if}
