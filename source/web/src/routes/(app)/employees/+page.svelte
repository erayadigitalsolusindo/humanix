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
    work_anywhere: boolean;
    device_bound_at?: string | null;
    bank_name?: string;
    bank_account_no?: string;
    bank_account_name?: string;
  };
  type FaceRow = { employee_id: string; consent_at: string; updated_at: string };
  type Item = { id: string; name: string; code?: string };
  type ImportReport = { total: number; valid: number; imported: number; errors: { row: number; fields: string[] }[] };

  let items = $state<Employee[]>([]);
  let faces = $state<Record<string, string>>({});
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
    ptkp_status: '',
    bank_name: '',
    bank_account_no: '',
    bank_account_name: ''
  });

  let csv = $state('');
  let report = $state<ImportReport | null>(null);
  let showImport = $state(false);
  let bankEdit = $state<{ id: string; name: string; bank_name: string; bank_account_no: string; bank_account_name: string } | null>(null);

  const canCreate = $derived(auth.can('employees', 'create'));
  const canEdit = $derived(auth.can('employees', 'edit'));

  // WFH: izinkan presensi di luar radius lokasi untuk karyawan ini.
  async function toggleWorkAnywhere(emp: Employee) {
    error = '';
    try {
      const res = await api<Employee>(`/api/v1/employees/${emp.id}/work-anywhere`, {
        method: 'PUT',
        body: JSON.stringify({ work_anywhere: !emp.work_anywhere })
      });
      emp.work_anywhere = res.work_anywhere;
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal mengubah izin WFH.';
    }
  }

  function openBankEdit(emp: Employee) {
    bankEdit = {
      id: emp.id,
      name: emp.name,
      bank_name: emp.bank_name ?? '',
      bank_account_no: emp.bank_account_no ?? '',
      bank_account_name: emp.bank_account_name ?? ''
    };
    message = '';
    error = '';
  }

  async function saveBank() {
    if (!bankEdit) return;
    busy = true;
    error = '';
    message = '';
    try {
      const res = await api<Employee>(`/api/v1/employees/${bankEdit.id}/bank`, {
        method: 'PUT',
        body: JSON.stringify({
          bank_name: bankEdit.bank_name,
          bank_account_no: bankEdit.bank_account_no,
          bank_account_name: bankEdit.bank_account_name
        })
      });
      const i = items.findIndex((e) => e.id === bankEdit!.id);
      if (i >= 0) {
        items[i] = {
          ...items[i],
          bank_name: res.bank_name,
          bank_account_no: res.bank_account_no,
          bank_account_name: res.bank_account_name
        };
      }
      message = `Rekening ${bankEdit.name} disimpan.`;
      bankEdit = null;
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal menyimpan rekening karyawan.';
      if (err instanceof ApiError && err.details?.fields) {
        error += ' ' + Object.entries(err.details.fields as Record<string, string>).map(([k, v]) => `${k}: ${v}`).join('; ');
      }
    } finally {
      busy = false;
    }
  }

  async function loadFaces() {
    try {
      const res = await api<{ items: FaceRow[] }>('/api/v1/attendance/faces');
      const m: Record<string, string> = {};
      for (const f of res.items) m[f.employee_id] = f.updated_at;
      faces = m;
    } catch {
      faces = {};
    }
  }

  async function load() {
    loading = true;
    error = '';
    try {
      const q = search.trim() ? `?search=${encodeURIComponent(search.trim())}` : '';
      const res = await api<{ items: Employee[]; total: number }>(`/api/v1/employees${q}`);
      items = res.items;
      total = res.total;
      await loadFaces();
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal memuat karyawan.';
    } finally {
      loading = false;
    }
  }

  // Hapus templat wajah karyawan (mis. karyawan keluar / ganti perangkat): karyawan daftar ulang di aplikasi.
  async function deleteFace(emp: Employee) {
    if (!confirm(`Hapus data wajah ${emp.name}? Karyawan harus mendaftar ulang wajah di aplikasi.`)) return;
    error = '';
    message = '';
    try {
      await api(`/api/v1/employees/${emp.id}/face`, { method: 'DELETE' });
      await loadFaces();
      message = `Data wajah ${emp.name} dihapus.`;
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal menghapus data wajah.';
    }
  }

  // Lepas ikatan perangkat karyawan agar bisa presensi dari perangkat baru (HR-ATT-04).
  async function resetDevice(emp: Employee) {
    if (!confirm(`Reset ikatan perangkat ${emp.name}? Karyawan bisa presensi dari perangkat baru.`)) return;
    error = '';
    message = '';
    try {
      await api(`/api/v1/employees/${emp.id}/device`, { method: 'DELETE' });
      await load();
      message = `Ikatan perangkat ${emp.name} direset.`;
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal mereset ikatan perangkat.';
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
      form = { ...form, employee_no: '', name: '', email: '', phone: '', nik: '', bank_name: '', bank_account_no: '', bank_account_name: '' };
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
      <div><label class="label" for="e-bank">Nama bank</label><input class="input" id="e-bank" bind:value={form.bank_name} placeholder="BCA / BRI / Mandiri" /></div>
      <div><label class="label" for="e-acc">Nomor rekening</label><input class="input" id="e-acc" bind:value={form.bank_account_no} /></div>
      <div><label class="label" for="e-accname">Nama pemilik rekening</label><input class="input" id="e-accname" bind:value={form.bank_account_name} placeholder="Sesuai buku tabungan" /></div>
      <div class="flex items-end"><button class="btn btn-primary w-full" type="submit" disabled={busy}>{busy ? 'Menyimpan…' : 'Simpan'}</button></div>
    </form>
  </div>
{/if}

{#if bankEdit && canEdit}
  <div class="card card-pad mt-5">
    <div class="flex items-center justify-between gap-2">
      <p class="card-title">Ubah rekening bank · {bankEdit.name}</p>
      <button class="btn btn-ghost" onclick={() => (bankEdit = null)}>Tutup</button>
    </div>
    <p class="mt-1 text-sm text-muted">Rekening dipakai untuk ekspor transfer gaji pada payroll final.</p>
    <form class="mt-4 grid gap-4 md:grid-cols-3" onsubmit={(e) => { e.preventDefault(); saveBank(); }}>
      <div><label class="label" for="bk-bank">Nama bank</label><input class="input" id="bk-bank" bind:value={bankEdit.bank_name} placeholder="BCA / BRI / Mandiri" /></div>
      <div><label class="label" for="bk-acc">Nomor rekening</label><input class="input" id="bk-acc" bind:value={bankEdit.bank_account_no} /></div>
      <div><label class="label" for="bk-name">Nama pemilik rekening</label><input class="input" id="bk-name" bind:value={bankEdit.bank_account_name} placeholder="Sesuai buku tabungan" /></div>
      <div class="flex gap-2 md:col-span-3">
        <button class="btn btn-primary" type="submit" disabled={busy}>{busy ? 'Menyimpan…' : 'Simpan rekening'}</button>
        <button class="btn btn-outline" type="button" onclick={() => (bankEdit = null)}>Batal</button>
      </div>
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
        <tr><th>Nomor</th><th>Nama</th><th>Departemen</th><th>Jabatan</th><th>Shift</th><th>Bergabung</th><th>Rekening</th><th title="Boleh presensi di luar radius lokasi">WFH</th><th>Wajah</th><th>Perangkat</th><th>Status</th></tr>
      </thead>
      <tbody>
        {#each items as emp (emp.id)}
          <tr>
            <td class="font-mono text-xs">{emp.employee_no}</td>
            <td>
              <a class="font-medium hover:underline" href="/employees/{emp.id}" title="Dokumen & keluarga">{emp.name}</a>
              <p class="text-xs text-muted">{emp.email ?? '—'}</p>
            </td>
            <td>{nameOf(departments, emp.department_id)}</td>
            <td>{nameOf(positions, emp.position_id)}</td>
            <td>{nameOf(shifts, emp.shift_id)}</td>
            <td>{emp.join_date}</td>
            <td>
              {#if emp.bank_account_no}
                <p class="font-mono text-xs">{emp.bank_account_no}</p>
                <p class="text-xs text-muted">{emp.bank_name || '—'}{emp.bank_account_name ? ` · ${emp.bank_account_name}` : ''}</p>
              {:else}
                <span class="text-xs text-muted">—</span>
              {/if}
              {#if canEdit}
                <button class="btn btn-outline mt-1 px-2 py-0.5 text-xs" onclick={() => openBankEdit(emp)} title="Ubah rekening bank karyawan">Edit</button>
              {/if}
            </td>
            <td>
              <input type="checkbox" checked={emp.work_anywhere} disabled={!canEdit} onchange={() => toggleWorkAnywhere(emp)} aria-label="WFH {emp.name}" />
            </td>
            <td>
              {#if faces[emp.id]}
                <span class="badge badge-success">Terdaftar</span>
                {#if canEdit}
                  <button class="btn btn-outline ml-1 px-2 py-0.5 text-xs" onclick={() => deleteFace(emp)} title="Hapus templat wajah karyawan">Hapus</button>
                {/if}
              {:else}
                <span class="text-xs text-muted">—</span>
              {/if}
            </td>
            <td>
              {#if emp.device_bound_at}
                <span class="badge badge-success">Terikat</span>
                <span class="block text-xs text-muted">sejak {new Date(emp.device_bound_at).toLocaleDateString('id-ID')}</span>
                {#if canEdit}
                  <button class="btn btn-outline mt-1 px-2 py-0.5 text-xs" onclick={() => resetDevice(emp)} title="Lepas ikatan perangkat agar karyawan bisa presensi dari perangkat baru">Reset</button>
                {/if}
              {:else}
                <span class="text-xs text-muted">Belum</span>
              {/if}
            </td>
            <td>
              <span class="badge {emp.status === 'active' ? 'badge-success' : 'badge-neutral'}">{emp.status === 'active' ? 'Aktif' : 'Nonaktif'}</span>
            </td>
          </tr>
        {:else}
          <tr><td colspan="11" class="text-center text-muted">Belum ada karyawan.</td></tr>
        {/each}
      </tbody>
    </table>
  </div>
{/if}
