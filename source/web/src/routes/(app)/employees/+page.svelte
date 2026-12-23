<script lang="ts">
  import { ask } from '#lib/alerts.svelte.ts';
  import { onMount } from 'svelte';
  import { ApiError, api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import ContractsPanel from '#lib/ContractsPanel.svelte';
  import Icon from '#lib/Icon.svelte';
  import { API_BASE, getAccessToken } from '#lib/tokens';

  type Employee = {
    id: string;
    employee_no: string;
    name: string;
    email?: string;
    branch_id: string | null;
    department_id: string | null;
    position_id: string | null;
    supervisor_id: string | null;
    shift_id: string | null;
    employment_status: string;
    join_date: string;
    status: string;
    work_anywhere: boolean;
    device_bound_at?: string | null;
    bank_name?: string;
    bank_account_no?: string;
    bank_account_name?: string;
    tax_residency?: string;
    pph26_rate?: number;
    pph21_dtp?: boolean;
  };
  type FaceRow = { employee_id: string; consent_at: string; updated_at: string };
  type CustomField = { id: string; key: string; label: string; field_type: string };
  type Item = { id: string; name: string; code?: string; is_active: boolean };
  type CareerRecord = {
    id: string;
    change_type: string;
    effective_date: string;
    from_branch_name: string;
    from_department_name: string;
    from_position_name: string;
    from_supervisor_name: string;
    to_branch_name: string;
    to_department_name: string;
    to_position_name: string;
    to_supervisor_name: string;
    note: string;
    created_at: string;
  };
  const careerLabels: Record<string, string> = {
    initial: 'Awal',
    promotion: 'Promosi',
    mutation: 'Mutasi',
    demotion: 'Demosi',
    other: 'Lainnya'
  };
  type ImportReport = { total: number; valid: number; imported: number; errors: { row: number; fields: string[] }[] };

  let items = $state<Employee[]>([]);
  let faces = $state<Record<string, string>>({});
  let customFields = $state<CustomField[]>([]);
  let customValues = $state<Record<string, Record<string, string>>>({});
  let total = $state(0);
  let branches = $state<Item[]>([]);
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
  let careerEmp = $state<Employee | null>(null);
  let contractEmp = $state<Employee | null>(null);
  let taxEdit = $state<{ id: string; name: string; tax_residency: string; pph26_rate: number; pph21_dtp: boolean } | null>(null);

  async function saveTax() {
    if (!taxEdit) return;
    busy = true;
    error = '';
    try {
      const res = await api<Employee>(`/api/v1/employees/${taxEdit.id}/tax`, {
        method: 'PUT',
        body: JSON.stringify({ tax_residency: taxEdit.tax_residency, pph26_rate: Number(taxEdit.pph26_rate), pph21_dtp: taxEdit.pph21_dtp })
      });
      const i = items.findIndex((e) => e.id === res.id);
      if (i >= 0) items[i] = { ...items[i], tax_residency: res.tax_residency, pph26_rate: res.pph26_rate, pph21_dtp: res.pph21_dtp };
      message = `Status pajak ${taxEdit.name} disimpan.`;
      taxEdit = null;
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal menyimpan status pajak.';
    } finally {
      busy = false;
    }
  }
  let career = $state<CareerRecord[]>([]);
  let careerLoading = $state(false);
  let careerForm = $state({
    change_type: 'promotion',
    effective_date: new Date().toISOString().slice(0, 10),
    branch_id: '',
    department_id: '',
    position_id: '',
    supervisor_id: '',
    note: ''
  });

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

  // Riwayat jabatan, mutasi, dan promosi (HR-EMP-06).
  function careerSummary(r: CareerRecord): string {
    if (r.change_type === 'initial') {
      return [r.to_position_name, r.to_department_name, r.to_branch_name].filter(Boolean).join(' · ') || '—';
    }
    const parts: string[] = [];
    const add = (label: string, from: string, to: string) => {
      if (from !== to) parts.push(`${label}: ${from || '—'} → ${to || '—'}`);
    };
    add('Jabatan', r.from_position_name, r.to_position_name);
    add('Departemen', r.from_department_name, r.to_department_name);
    add('Cabang', r.from_branch_name, r.to_branch_name);
    add('Atasan', r.from_supervisor_name, r.to_supervisor_name);
    return parts.join(' · ') || '—';
  }

  async function loadCareer() {
    if (!careerEmp) return;
    careerLoading = true;
    try {
      const res = await api<{ items: CareerRecord[] }>(`/api/v1/employees/${careerEmp.id}/career`);
      career = res.items;
    } catch (err) {
      career = [];
      error = err instanceof ApiError ? err.message : 'Gagal memuat riwayat jabatan.';
    } finally {
      careerLoading = false;
    }
  }

  async function openCareer(emp: Employee) {
    careerEmp = emp;
    error = '';
    message = '';
    careerForm = {
      change_type: 'promotion',
      effective_date: new Date().toISOString().slice(0, 10),
      branch_id: emp.branch_id ?? '',
      department_id: emp.department_id ?? '',
      position_id: emp.position_id ?? '',
      supervisor_id: emp.supervisor_id ?? '',
      note: ''
    };
    await loadCareer();
  }

  async function saveCareer() {
    if (!careerEmp) return;
    busy = true;
    error = '';
    message = '';
    try {
      const body: Record<string, unknown> = {
        change_type: careerForm.change_type,
        effective_date: careerForm.effective_date,
        note: careerForm.note
      };
      if (careerForm.branch_id) body.branch_id = careerForm.branch_id;
      if (careerForm.department_id) body.department_id = careerForm.department_id;
      if (careerForm.position_id) body.position_id = careerForm.position_id;
      if (careerForm.supervisor_id) body.supervisor_id = careerForm.supervisor_id;
      const id = careerEmp.id;
      await api(`/api/v1/employees/${id}/career`, { method: 'POST', body: JSON.stringify(body) });
      await load();
      const updated = items.find((e) => e.id === id);
      if (updated) careerEmp = updated;
      careerForm.note = '';
      await loadCareer();
      message = `Riwayat jabatan ${careerEmp?.name ?? ''} disimpan.`;
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal menyimpan riwayat jabatan.';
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
      const [res, matrix] = await Promise.all([
        api<{ items: Employee[]; total: number }>(`/api/v1/employees${q}`),
        api<{ fields: CustomField[]; values: Record<string, Record<string, string>> }>('/api/v1/employee-fields/values').catch(() => ({ fields: [] as CustomField[], values: {} }))
      ]);
      items = res.items;
      total = res.total;
      customFields = matrix.fields ?? [];
      customValues = matrix.values ?? {};
      await loadFaces();
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal memuat karyawan.';
    } finally {
      loading = false;
    }
  }

  // Hapus templat wajah karyawan (mis. karyawan keluar / ganti perangkat): karyawan daftar ulang di aplikasi.
  async function deleteFace(emp: Employee) {
    if (!(await ask(`Hapus data wajah ${emp.name}? Karyawan harus mendaftar ulang wajah di aplikasi.`))) return;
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

  const canDelete = $derived(auth.can('employees', 'delete'));
  const rupiah = (n: number) => 'Rp' + n.toLocaleString('id-ID');

  async function setStatus(emp: Employee) {
    const off = emp.status === 'active';
    if (!(await ask(off
      ? `Nonaktifkan ${emp.name}? Semua datanya tetap tersimpan. Data wajah, ikatan perangkat, dan akses IAS dicabut.`
      : `Aktifkan kembali ${emp.name}? Akses IAS dan data wajah harus diberikan ulang.`))) return;
    error = '';
    message = '';
    try {
      if (off) await api(`/api/v1/employees/${emp.id}`, { method: 'DELETE' });
      else await api(`/api/v1/employees/${emp.id}/activate`, { method: 'POST' });
      await load();
      message = `${emp.name} ${off ? 'dinonaktifkan' : 'diaktifkan kembali'}.`;
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Gagal mengubah status karyawan.';
    }
  }

  async function purge(emp: Employee) {
    error = '';
    message = '';
    try {
      const x = await api<{ final_payslips: number; cash_advance_remaining: number; assets: number; subordinates: number }>(`/api/v1/employees/${emp.id}/permanent`);
      const notes = [
        x.final_payslips > 0 && `- ${x.final_payslips} slip gaji final: slip dan bukti potong 1721-A1 tidak bisa dibuka lagi; angkanya tetap di payroll tanpa nama.`,
        x.cash_advance_remaining > 0 && `- Sisa kasbon ${rupiah(x.cash_advance_remaining)} ikut terhapus.`,
        x.assets > 0 && `- ${x.assets} aset yang masih dipegang menjadi tersedia.`,
        x.subordinates > 0 && `- ${x.subordinates} bawahan menjadi tanpa atasan langsung.`
      ].filter(Boolean);
      const typed = prompt(
        `HAPUS PERMANEN ${emp.name}\n\nPresensi, cuti, gaji, dokumen, akun login, dan akses IAS dihapus dan tidak bisa dikembalikan.\n${notes.join('\n')}\n\nKetik nomor karyawan ${emp.employee_no} untuk melanjutkan:`
      );
      if (typed === null) return;
      if (typed.trim() !== emp.employee_no) {
        error = 'Nomor karyawan tidak cocok. Tidak ada yang dihapus.';
        return;
      }
      await api(`/api/v1/employees/${emp.id}/permanent`, { method: 'DELETE' });
      await load();
      message = `${emp.name} dihapus permanen.`;
    } catch (err) {
      const msg = err instanceof ApiError ? err.message : 'Gagal menghapus karyawan.';
      await load(); // bisa jadi sudah nonaktif walau belum terhapus (IAS tidak menjawab)
      error = msg;
    }
  }

  // Lepas ikatan perangkat karyawan agar bisa presensi dari perangkat baru (HR-ATT-04).
  async function resetDevice(emp: Employee) {
    if (!(await ask(`Reset ikatan perangkat ${emp.name}? Karyawan bisa presensi dari perangkat baru.`))) return;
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
        const [b, d, p, s] = await Promise.all([
          api<{ items: Item[] }>('/api/v1/branches'),
          api<{ items: Item[] }>('/api/v1/departments'),
          api<{ items: Item[] }>('/api/v1/positions'),
          api<{ items: Item[] }>('/api/v1/shifts')
        ]);
        branches = b.items;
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

  let xlsx = $state(''); // base64 berkas Excel; bila terisi menggantikan CSV
  let xlsxName = $state('');

  function pickXLSX(e: Event & { currentTarget: HTMLInputElement }) {
    const file = e.currentTarget.files?.[0];
    e.currentTarget.value = '';
    report = null;
    if (!file) return;
    if (file.size > 2_900_000) {
      error = 'Berkas Excel maks ±2,9 MB.';
      return;
    }
    const r = new FileReader();
    r.onload = () => {
      xlsx = String(r.result);
      xlsxName = file.name;
    };
    r.readAsDataURL(file);
  }

  async function exportEmployees(format: 'csv' | 'xlsx') {
    error = '';
    try {
      const res = await fetch(`${API_BASE}/api/v1/employees/export?format=${format}`, { headers: { Authorization: `Bearer ${getAccessToken() ?? ''}` } });
      if (!res.ok) throw new Error('Gagal mengekspor karyawan.');
      const url = URL.createObjectURL(await res.blob());
      const el = document.createElement('a');
      el.href = url;
      el.download = `karyawan.${format}`;
      el.click();
      URL.revokeObjectURL(url);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Gagal mengekspor karyawan.';
    }
  }

  async function runImport(dryRun: boolean) {
    busy = true;
    error = '';
    report = null;
    try {
      report = await api<ImportReport>('/api/v1/employees/import', {
        method: 'POST',
        body: JSON.stringify(xlsx ? { xlsx, dry_run: dryRun } : { csv, dry_run: dryRun })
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
    <h1 class="text-2xl font-semibold">Karyawan</h1>
    <p class="mt-1 text-sm text-muted">{total} karyawan terdaftar di perusahaan aktif.</p>
  </div>
  <div class="flex flex-wrap items-center gap-2">
    <button class="btn btn-ghost" onclick={() => exportEmployees('csv')} title="Ekspor semua karyawan (CSV)">Ekspor CSV</button>
    <button class="btn btn-ghost" onclick={() => exportEmployees('xlsx')} title="Ekspor semua karyawan (Excel)">Excel</button>
    {#if canCreate}
      <button class="btn btn-outline" onclick={() => (showImport = !showImport)}><Icon name="upload" /> Impor CSV/Excel</button>
      <button class="btn btn-primary" onclick={() => (showForm = !showForm)}><Icon name="plus" /> Tambah karyawan</button>
    {/if}
  </div>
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
          <option value="">Pilih…</option>
          {#each departments.filter((x) => x.is_active) as d (d.id)}<option value={d.id}>{d.name}</option>{/each}
        </select>
      </div>
      <div>
        <label class="label" for="e-pos">Jabatan</label>
        <select class="input" id="e-pos" bind:value={form.position_id}>
          <option value="">Pilih…</option>
          {#each positions.filter((x) => x.is_active) as p (p.id)}<option value={p.id}>{p.name}</option>{/each}
        </select>
      </div>
      <div>
        <label class="label" for="e-shift">Shift</label>
        <select class="input" id="e-shift" bind:value={form.shift_id}>
          <option value="">Pilih…</option>
          {#each shifts.filter((x) => x.is_active) as s (s.id)}<option value={s.id}>{s.name}</option>{/each}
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

{#if taxEdit && canEdit}
  <div class="card card-pad mt-5">
    <div class="flex items-center justify-between gap-2">
      <p class="card-title">Status pajak · {taxEdit.name}</p>
      <button class="btn btn-ghost" onclick={() => (taxEdit = null)}>Tutup</button>
    </div>
    <form class="mt-4 grid gap-4 md:grid-cols-3" onsubmit={(e) => { e.preventDefault(); saveTax(); }}>
      <div>
        <label class="label" for="tx-res">Subjek pajak</label>
        <select class="input" id="tx-res" bind:value={taxEdit.tax_residency}>
          <option value="resident">Dalam negeri (PPh 21)</option>
          <option value="non_resident">WNA non-residen (PPh 26)</option>
        </select>
      </div>
      {#if taxEdit.tax_residency === 'non_resident'}
        <div>
          <label class="label" for="tx-rate">Tarif PPh 26 (%)</label>
          <input class="input" id="tx-rate" type="number" min="0" max="20" step="0.01" bind:value={taxEdit.pph26_rate} />
          <p class="mt-1 text-xs text-muted">20% dari bruto; isi tarif P3B bila ada SKD/DGT.</p>
        </div>
      {:else}
        <label class="flex items-start gap-2 text-sm">
          <input type="checkbox" class="mt-1" bind:checked={taxEdit.pph21_dtp} />
          <span><span class="font-semibold">PPh 21 DTP</span><span class="block text-xs text-muted">Ditanggung pemerintah: tetap dihitung & dilaporkan, tidak memotong gaji.</span></span>
        </label>
      {/if}
      <div class="flex items-end"><button class="btn btn-primary" disabled={busy}>Simpan</button></div>
    </form>
  </div>
{/if}

{#if careerEmp}
  <div class="card card-pad mt-5">
    <div class="flex items-center justify-between gap-2">
      <p class="card-title">Riwayat jabatan · {careerEmp.name}</p>
      <button class="btn btn-ghost" onclick={() => (careerEmp = null)}>Tutup</button>
    </div>
    {#if canEdit && careerEmp.status === 'active'}
      <p class="mt-1 text-sm text-muted">Catat promosi, mutasi, atau demosi. Penempatan karyawan langsung diperbarui.</p>
      <form class="mt-4 grid gap-4 md:grid-cols-3" onsubmit={(e) => { e.preventDefault(); saveCareer(); }}>
        <div>
          <label class="label" for="cr-type">Jenis</label>
          <select class="input" id="cr-type" bind:value={careerForm.change_type}>
            <option value="promotion">Promosi</option>
            <option value="mutation">Mutasi</option>
            <option value="demotion">Demosi</option>
            <option value="other">Lainnya</option>
          </select>
        </div>
        <div><label class="label" for="cr-date">Tanggal efektif</label><input class="input" id="cr-date" type="date" bind:value={careerForm.effective_date} required /></div>
        <div><label class="label" for="cr-note">Catatan</label><input class="input" id="cr-note" maxlength="500" placeholder="Opsional" bind:value={careerForm.note} /></div>
        <div>
          <label class="label" for="cr-branch">Cabang</label>
          <select class="input" id="cr-branch" bind:value={careerForm.branch_id}>
            <option value="">Pilih…</option>
            {#each branches.filter((x) => x.is_active) as b (b.id)}<option value={b.id}>{b.name}</option>{/each}
          </select>
        </div>
        <div>
          <label class="label" for="cr-dept">Departemen</label>
          <select class="input" id="cr-dept" bind:value={careerForm.department_id}>
            <option value="">Pilih…</option>
            {#each departments.filter((x) => x.is_active) as d (d.id)}<option value={d.id}>{d.name}</option>{/each}
          </select>
        </div>
        <div>
          <label class="label" for="cr-pos">Jabatan</label>
          <select class="input" id="cr-pos" bind:value={careerForm.position_id}>
            <option value="">Pilih…</option>
            {#each positions.filter((x) => x.is_active) as p (p.id)}<option value={p.id}>{p.name}</option>{/each}
          </select>
        </div>
        <div class="md:col-span-2">
          <label class="label" for="cr-sup">Atasan langsung</label>
          <select class="input" id="cr-sup" bind:value={careerForm.supervisor_id}>
            <option value="">Pilih…</option>
            {#each items.filter((e) => e.id !== careerEmp?.id) as e (e.id)}<option value={e.id}>{e.name} ({e.employee_no})</option>{/each}
          </select>
        </div>
        <div class="flex items-end">
          <button class="btn btn-primary w-full" type="submit" disabled={busy}>{busy ? 'Menyimpan…' : 'Simpan perubahan'}</button>
        </div>
      </form>
    {:else if careerEmp.status !== 'active'}
      <p class="mt-1 text-sm text-muted">Karyawan nonaktif: riwayat hanya bisa dilihat.</p>
    {/if}
    <div class="table-wrap mt-4">
      <table class="table">
        <thead><tr><th>Tanggal efektif</th><th>Jenis</th><th>Perubahan</th><th>Catatan</th></tr></thead>
        <tbody>
          {#if careerLoading}
            <tr><td colspan="4" class="text-center text-sm text-muted">Memuat…</td></tr>
          {:else}
            {#each career as r (r.id)}
              <tr>
                <td class="whitespace-nowrap">{r.effective_date}</td>
                <td><span class="badge badge-neutral">{careerLabels[r.change_type] ?? r.change_type}</span></td>
                <td>{careerSummary(r)}</td>
                <td>{r.note || '—'}</td>
              </tr>
            {:else}
              <tr><td colspan="4" class="text-center text-sm text-muted">Belum ada riwayat jabatan.</td></tr>
            {/each}
          {/if}
        </tbody>
      </table>
    </div>
  </div>
{/if}

{#if contractEmp}
  <ContractsPanel employee={contractEmp} {canEdit} onclose={() => (contractEmp = null)} />
{/if}

{#if showImport && canCreate}
  <div class="card card-pad mt-5">
    <p class="card-title">Impor karyawan dari CSV</p>
    <p class="mt-1 text-sm text-muted">
      Kolom wajib: <code class="kbd">employee_no</code>, <code class="kbd">name</code>. Kolom opsional: email, phone, nik, department_code, position_code, branch_code, shift_name, employment_status, join_date, ptkp_status.
    </p>
    <textarea class="input mt-3 h-40 font-mono text-xs" placeholder="employee_no,name,email,department_code,shift_name&#10;E001,Budi,budi@contoh.id,FARM,Reguler" bind:value={csv}></textarea>
    <div class="mt-3 flex flex-wrap items-center gap-2">
      <label class="btn btn-outline cursor-pointer">
        Pilih berkas Excel (.xlsx)
        <input class="hidden" type="file" accept=".xlsx,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" onchange={pickXLSX} />
      </label>
      {#if xlsx}
        <span class="text-sm">{xlsxName}</span>
        <button class="btn btn-ghost" onclick={() => { xlsx = ''; xlsxName = ''; report = null; }}>Batal</button>
      {:else}
        <span class="text-xs text-muted">Kolom sama dengan CSV / hasil Ekspor (baris 1 = header).</span>
      {/if}
    </div>
    <div class="mt-3 flex flex-wrap gap-2">
      <button class="btn btn-outline" onclick={() => runImport(true)} disabled={busy || (!csv.trim() && !xlsx)}>Pratinjau</button>
      <button class="btn btn-primary" onclick={() => runImport(false)} disabled={busy || (!csv.trim() && !xlsx)}>Impor</button>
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
        <tr>
          <th>Nomor</th><th>Nama</th><th>Departemen</th><th>Jabatan</th><th>Shift</th><th>Bergabung</th><th>Rekening</th><th title="Boleh presensi di luar radius lokasi">WFH</th><th>Wajah</th><th>Perangkat</th>
          {#each customFields as f (f.id)}<th>{f.label}</th>{/each}
          <th>Status</th>
        </tr>
      </thead>
      <tbody>
        {#each items as emp (emp.id)}
          <tr>
            <td class="font-mono text-xs">{emp.employee_no}</td>
            <td>
              <a class="font-medium hover:underline" href="/employees/{emp.id}" title="Dokumen & keluarga">{emp.name}</a>
              <p class="text-xs text-muted">{emp.email ?? '—'}</p>
              <button class="btn btn-outline mt-1 px-2 py-0.5 text-xs" onclick={() => openCareer(emp)} title="Riwayat jabatan, mutasi, dan promosi">Riwayat jabatan</button>
              <button class="btn btn-outline mt-1 px-2 py-0.5 text-xs" onclick={() => (contractEmp = emp)} title="Kontrak kerja dan PDF">Kontrak</button>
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
                <button class="btn btn-outline mt-1 px-2 py-0.5 text-xs" onclick={() => (taxEdit = { id: emp.id, name: emp.name, tax_residency: emp.tax_residency ?? 'resident', pph26_rate: emp.pph26_rate ?? 20, pph21_dtp: emp.pph21_dtp ?? false })} title="Status pajak: PPh 26 WNA / PPh 21 DTP">Pajak</button>
                {#if emp.tax_residency === 'non_resident'}<span class="badge badge-info mt-1">PPh 26</span>{:else if emp.pph21_dtp}<span class="badge badge-info mt-1">DTP</span>{/if}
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
            {#each customFields as f (f.id)}
              <td>{customValues[emp.id]?.[f.key] || '—'}</td>
            {/each}
            <td>
              <span class="badge {emp.status === 'active' ? 'badge-success' : 'badge-neutral'}">{emp.status === 'active' ? 'Aktif' : 'Nonaktif'}</span>
              {#if canDelete}
                <button class="btn btn-outline mt-1 px-2 py-0.5 text-xs" onclick={() => setStatus(emp)}>{emp.status === 'active' ? 'Nonaktifkan' : 'Aktifkan'}</button>
                <button class="btn btn-outline mt-1 px-2 py-0.5 text-xs text-danger" onclick={() => purge(emp)} aria-label="Hapus permanen {emp.name}">Hapus</button>
              {/if}
            </td>
          </tr>
        {:else}
          <tr><td colspan={11 + customFields.length} class="text-center text-muted">Belum ada karyawan.</td></tr>
        {/each}
      </tbody>
    </table>
  </div>
{/if}
