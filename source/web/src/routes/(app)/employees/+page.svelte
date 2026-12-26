<script lang="ts">
  import { onMount } from 'svelte';
  import { errText } from '#lib/act';
  import { notify } from '#lib/alerts.svelte.ts';
  import { api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';
  import EmployeeChatInvites from '#lib/EmployeeChatInvites.svelte';
  import { employmentLabels, fmtDate, initials, tenure } from '#lib/employee';
  import { API_BASE, getAccessToken } from '#lib/tokens';

  type Employee = {
    id: string;
    employee_no: string;
    name: string;
    email?: string;
    branch_id: string | null;
    department_id: string | null;
    position_id: string | null;
    shift_id: string | null;
    employment_status: string;
    join_date: string;
    end_date?: string;
    status: string;
    account_id: string | null;
    work_anywhere: boolean;
    device_bound_at?: string | null;
    bank_account_no?: string;
  };
  type CustomField = { id: string; key: string; label: string };
  type Item = { id: string; name: string; is_active: boolean };
  type ImportReport = { total: number; valid: number; imported: number; errors: { row: number; fields: string[] }[] };
  const LIMIT = 50;

  let items = $state<Employee[]>([]);
  let total = $state(0);
  let page = $state(1);
  let search = $state('');
  let status = $state('');
  let department = $state('');
  let stats = $state<{ active: number; inactive: number; avg_tenure_years: number } | null>(null);
  let faces = $state<Set<string> | null>(null); // null = gagal/belum dimuat
  let customFields = $state<CustomField[]>([]);
  let customValues = $state<Record<string, Record<string, string>>>({});
  let branches = $state<Item[]>([]);
  let departments = $state<Item[]>([]);
  let positions = $state<Item[]>([]);
  let shifts = $state<Item[]>([]);
  let loading = $state(true);
  let error = $state('');
  let dialog = $state<'' | 'add' | 'import'>('');
  let formError = $state('');
  let busy = $state(false);

  const emptyForm = {
    employee_no: '', name: '', email: '', phone: '', nik: '', department_id: '', position_id: '', shift_id: '', employment_status: 'permanent',
    join_date: new Date().toLocaleDateString('sv-SE'), ptkp_status: '', bank_name: '', bank_account_no: '', bank_account_name: ''
  };
  let form = $state({ ...emptyForm });
  let csv = $state('');
  let xlsx = $state(''); // base64 berkas Excel; bila terisi menggantikan CSV
  let xlsxName = $state('');
  let report = $state<ImportReport | null>(null);

  const canCreate = $derived(auth.can('employees', 'create'));
  const pages = $derived(Math.max(1, Math.ceil(total / LIMIT)));
  const filtered = $derived(!!(search.trim() || status || department));
  const nameOf = (list: Item[], id: string | null) => list.find((x) => x.id === id)?.name ?? '';
  const modal = (el: HTMLDialogElement) => el.showModal();

  let seq = 0;
  let timer = 0;
  async function load(p = 1) {
    clearTimeout(timer);
    const mine = ++seq;
    loading = true;
    error = '';
    try {
      const q = new URLSearchParams({ page: String(p), limit: String(LIMIT), search: search.trim(), status, department_id: department });
      const res = await api<{ items: Employee[]; total: number }>(`/api/v1/employees?${q}`);
      if (mine !== seq) return; // sudah ada pencarian yang lebih baru
      items = res.items;
      total = res.total;
      page = p;
    } catch (err) {
      if (mine === seq) error = errText(err, 'Gagal memuat karyawan.');
    } finally {
      if (mine === seq) loading = false;
    }
  }
  function typed() {
    clearTimeout(timer);
    timer = window.setTimeout(load, 300);
  }

  // Pelengkap tabel; daftar karyawan tetap tampil bila salah satunya gagal.
  function loadExtras() {
    api<NonNullable<typeof stats>>('/api/v1/employee-stats?months=1').then((r) => (stats = r)).catch(() => undefined);
    api<{ items: { employee_id: string }[] }>('/api/v1/attendance/faces').then((r) => (faces = new Set(r.items.map((f) => f.employee_id)))).catch(() => undefined);
    api<{ fields: CustomField[]; values: Record<string, Record<string, string>> }>('/api/v1/employee-fields/values')
      .then((r) => { customFields = r.fields ?? []; customValues = r.values ?? {}; })
      .catch(() => undefined);
  }

  onMount(() => {
    load();
    loadExtras();
    if (!auth.can('organization', 'view')) return;
    const ref = (path: string) => api<{ items: Item[] }>(`/api/v1/${path}`).then((r) => r.items).catch(() => []);
    ref('branches').then((r) => (branches = r));
    ref('departments').then((r) => (departments = r));
    ref('positions').then((r) => (positions = r));
    ref('shifts').then((r) => (shifts = r));
  });

  function openDialog(d: 'add' | 'import') {
    formError = '';
    report = null;
    dialog = d;
  }

  async function createEmployee() {
    busy = true;
    formError = '';
    try {
      await api('/api/v1/employees', {
        method: 'POST',
        body: JSON.stringify({ ...form, department_id: form.department_id || null, position_id: form.position_id || null, shift_id: form.shift_id || null })
      });
      notify('success', `${form.name} ditambahkan.`);
      form = { ...emptyForm };
      dialog = '';
      load();
      loadExtras();
    } catch (err) {
      formError = errText(err, 'Gagal menambah karyawan.');
    } finally {
      busy = false;
    }
  }

  function pickXLSX(e: Event & { currentTarget: HTMLInputElement }) {
    const file = e.currentTarget.files?.[0];
    e.currentTarget.value = '';
    report = null;
    if (!file) return;
    if (file.size > 2_900_000) {
      formError = 'Berkas Excel maks ±2,9 MB.';
      return;
    }
    const r = new FileReader();
    r.onload = () => {
      xlsx = String(r.result);
      xlsxName = file.name;
    };
    r.readAsDataURL(file);
  }

  async function runImport(dryRun: boolean) {
    busy = true;
    formError = '';
    report = null;
    try {
      report = await api<ImportReport>('/api/v1/employees/import', { method: 'POST', body: JSON.stringify(xlsx ? { xlsx, dry_run: dryRun } : { csv, dry_run: dryRun }) });
      if (!dryRun) {
        load();
        loadExtras();
      }
    } catch (err) {
      formError = errText(err, 'Gagal memproses berkas.');
    } finally {
      busy = false;
    }
  }

  async function exportEmployees(format: 'csv' | 'xlsx') {
    try {
      const res = await fetch(`${API_BASE}/api/v1/employees/export?format=${format}`, { headers: { Authorization: `Bearer ${getAccessToken() ?? ''}` } });
      if (!res.ok) throw new Error();
      const url = URL.createObjectURL(await res.blob());
      const el = document.createElement('a');
      el.href = url;
      el.download = `karyawan.${format}`;
      el.click();
      URL.revokeObjectURL(url);
    } catch {
      notify('danger', 'Gagal mengekspor karyawan.');
    }
  }
</script>

{#snippet stat(value: string | number, label: string)}
  <div class="rounded-xl border border-slate-200 bg-white px-4 py-2"><div class="text-lg font-semibold">{value}</div>{label}</div>
{/snippet}

{#snippet ready(ok: boolean | undefined, icon: string, label: string)}
  {@const text = `${label}: ${ok === undefined ? 'tidak diketahui' : ok ? 'sudah ada' : 'belum ada'}`}
  <span class="grid h-6 w-6 place-items-center rounded-md {ok ? 'bg-success-soft text-success' : 'bg-slate-100 text-slate-400 opacity-60'}" role="img" title={text} aria-label={text}><i class="icon-{icon}" aria-hidden="true"></i></span>
{/snippet}

{#snippet field(id: string, label: string, key: keyof typeof emptyForm, type = 'text', required = false, placeholder = '')}
  <div><label class="label" for={id}>{label}{required ? ' *' : ''}</label><input class="input" {id} {type} {required} {placeholder} bind:value={form[key]} /></div>
{/snippet}

{#snippet pick(id: string, label: string, key: 'department_id' | 'position_id' | 'shift_id', list: Item[])}
  <div>
    <label class="label" for={id}>{label}</label>
    <select class="input" {id} bind:value={form[key]}>
      <option value="">— pilih —</option>
      {#each list.filter((x) => x.is_active) as x (x.id)}<option value={x.id}>{x.name}</option>{/each}
    </select>
  </div>
{/snippet}

<div class="flex flex-wrap items-end justify-between gap-3">
  <div>
    <h1 class="text-xl font-semibold">Karyawan</h1>
    <p class="text-sm text-slate-500">Klik nama untuk membuka profil, akun login, kontrak, dan dokumennya.</p>
  </div>
  {#if stats}
    <div class="flex gap-2 text-center text-xs">
      {@render stat(stats.active, 'Aktif')}
      {@render stat(stats.inactive, 'Nonaktif')}
      {@render stat(`${stats.avg_tenure_years.toLocaleString('id-ID', { maximumFractionDigits: 1 })} th`, 'Rata-rata masa kerja')}
    </div>
  {/if}
</div>

<section class="mt-4 rounded-xl border border-slate-200 bg-white">
  <div class="flex flex-wrap items-center gap-2 border-b border-slate-200 p-3">
    <div class="relative min-w-52 flex-1">
      <i class="icon-search absolute left-2.5 top-1/2 -translate-y-1/2 text-slate-400" aria-hidden="true"></i>
      <input type="search" class="input !pl-8" placeholder="Cari nama, nomor, email, atau NIK…" aria-label="Cari karyawan" data-nofl bind:value={search} oninput={typed} />
    </div>
    <select class="input !w-auto" aria-label="Saring status" bind:value={status} onchange={() => load()}>
      <option value="">Semua status</option><option value="active">Aktif</option><option value="inactive">Nonaktif</option>
    </select>
    {#if departments.length}
      <select class="input !w-auto max-w-52" aria-label="Saring departemen" bind:value={department} onchange={() => load()}>
        <option value="">Semua departemen</option>
        {#each departments as d (d.id)}<option value={d.id}>{d.name}</option>{/each}
      </select>
    {/if}
    <span class="mx-1 hidden h-6 w-px bg-slate-200 lg:block"></span>
    <button class="btn btn-ghost" onclick={() => exportEmployees('xlsx')} title="Ekspor semua karyawan ke Excel">Ekspor Excel</button>
    <button class="btn btn-ghost" data-noicon onclick={() => exportEmployees('csv')} title="Ekspor semua karyawan ke CSV">CSV</button>
    {#if auth.can('employees', 'edit')}<EmployeeChatInvites />{/if}
    {#if canCreate}
      <button class="btn btn-outline" onclick={() => openDialog('import')}>Impor</button>
      <button class="btn btn-primary" onclick={() => openDialog('add')}>Tambah karyawan</button>
    {/if}
  </div>

  {#if error}
    <p class="px-4 py-8 text-center text-sm text-danger" role="alert">{error} <button class="btn btn-outline btn-sm ml-2" onclick={() => load(page)}>Muat ulang</button></p>
  {:else}
    <div class="overflow-x-auto transition-opacity {loading ? 'opacity-50' : ''}" aria-busy={loading}>
      <table class="table" data-nofilter>
        <thead>
          <tr>
            <th>Karyawan</th><th>Jabatan</th><th>Kepegawaian</th><th>Shift</th><th>Kelengkapan</th>
            {#each customFields as f (f.id)}<th>{f.label}</th>{/each}
            <th>Status</th>
          </tr>
        </thead>
        <tbody>
          {#each items as emp (emp.id)}
            <tr>
              <td>
                <div class="flex items-center gap-3 py-0.5">
                  <span class="avatar !h-8 !w-8 {emp.status === 'active' ? '' : 'opacity-50'}">{initials(emp.name)}</span>
                  <div class="min-w-0">
                    <a class="block max-w-64 truncate font-medium hover:text-primary-700 hover:underline" href="/employees/{emp.id}">{emp.name}</a>
                    <p class="max-w-64 truncate text-xs text-slate-500"><span class="font-mono">{emp.employee_no}</span>{emp.email ? ` · ${emp.email}` : ''}</p>
                  </div>
                </div>
              </td>
              <td>
                <p>{nameOf(positions, emp.position_id) || '—'}</p>
                <p class="text-xs text-slate-500">{[nameOf(departments, emp.department_id), nameOf(branches, emp.branch_id)].filter(Boolean).join(' · ')}</p>
              </td>
              <td>
                <p>{employmentLabels[emp.employment_status] ?? emp.employment_status}{#if emp.status === 'active'}<span class="text-slate-500"> · {tenure(emp.join_date)}</span>{/if}</p>
                <p class="text-xs text-slate-500">{emp.end_date ? `s.d. ${fmtDate(emp.end_date)}` : `Sejak ${fmtDate(emp.join_date)}`}</p>
              </td>
              <td>{nameOf(shifts, emp.shift_id) || '—'}{#if emp.work_anywhere}<span class="badge badge-info ml-1.5" title="Boleh presensi di luar radius lokasi">WFH</span>{/if}</td>
              <td>
                <div class="flex gap-1">
                  {@render ready(!!emp.account_id, 'key-round', 'Akun login')}
                  {@render ready(faces?.has(emp.id), 'scan-face', 'Data wajah')}
                  {@render ready(!!emp.device_bound_at, 'smartphone', 'Perangkat presensi')}
                  {@render ready(!!emp.bank_account_no, 'landmark', 'Rekening gaji')}
                </div>
              </td>
              {#each customFields as f (f.id)}<td>{customValues[emp.id]?.[f.key] || '—'}</td>{/each}
              <td><span class="badge {emp.status === 'active' ? 'badge-success' : 'badge-neutral'}">{emp.status === 'active' ? 'Aktif' : 'Nonaktif'}</span></td>
            </tr>
          {:else}
            <tr><td colspan={6 + customFields.length} class="!py-10 text-center text-slate-500">{loading ? 'Memuat…' : filtered ? 'Tidak ada karyawan yang cocok.' : 'Belum ada karyawan.'}</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
    <div class="flex items-center justify-between gap-3 border-t border-slate-200 px-3 py-2 text-xs text-slate-500">
      <span>{total ? `${(page - 1) * LIMIT + 1}–${(page - 1) * LIMIT + items.length} dari ${total} karyawan` : '0 karyawan'}</span>
      {#if pages > 1}
        <span class="flex items-center gap-1">
          <button class="ic-btn" title="Halaman sebelumnya" aria-label="Halaman sebelumnya" disabled={page <= 1 || loading} onclick={() => load(page - 1)}><i class="icon-chevron-left" aria-hidden="true"></i></button>
          {page} / {pages}
          <button class="ic-btn" title="Halaman berikutnya" aria-label="Halaman berikutnya" disabled={page >= pages || loading} onclick={() => load(page + 1)}><i class="icon-chevron-right" aria-hidden="true"></i></button>
        </span>
      {/if}
    </div>
  {/if}
</section>

{#if dialog === 'add'}
  <dialog {@attach modal} aria-labelledby="add-title" class="m-auto w-[min(94vw,46rem)] rounded-2xl border border-slate-200 bg-white p-0 text-slate-800 shadow-2xl backdrop:bg-slate-950/40" onclose={() => (dialog = '')}>
    <form class="space-y-4 p-5" onsubmit={(e) => { e.preventDefault(); createEmployee(); }}>
      <div>
        <h2 id="add-title" class="font-semibold">Tambah karyawan</h2>
        <p class="text-sm text-slate-500">Data lain dan akun login dilengkapi di halaman detail.</p>
      </div>
      {#if formError}<p class="rounded-xl border border-danger/40 bg-danger-soft px-4 py-2 text-sm text-danger" role="alert">{formError}</p>{/if}
      <div class="grid gap-3 sm:grid-cols-2 md:grid-cols-3">
        {@render field('e-no', 'Nomor karyawan', 'employee_no', 'text', true)}
        {@render field('e-name', 'Nama lengkap', 'name', 'text', true)}
        {@render field('e-nik', 'NIK', 'nik')}
        {@render field('e-email', 'Email', 'email', 'email')}
        {@render field('e-phone', 'Telepon', 'phone')}
        {@render field('e-ptkp', 'Status PTKP', 'ptkp_status', 'text', false, 'TK/0')}
        {@render pick('e-dept', 'Departemen', 'department_id', departments)}
        {@render pick('e-pos', 'Jabatan', 'position_id', positions)}
        {@render pick('e-shift', 'Shift', 'shift_id', shifts)}
        <div>
          <label class="label" for="e-status">Status kepegawaian</label>
          <select class="input" id="e-status" bind:value={form.employment_status}>{#each Object.entries(employmentLabels) as [k, v] (k)}<option value={k}>{v}</option>{/each}</select>
        </div>
        {@render field('e-join', 'Tanggal bergabung', 'join_date', 'date', true)}
        {@render field('e-bank', 'Nama bank', 'bank_name', 'text', false, 'BCA / BRI / Mandiri')}
        {@render field('e-acc', 'Nomor rekening', 'bank_account_no')}
        {@render field('e-accname', 'Nama pemilik rekening', 'bank_account_name')}
      </div>
      <div class="flex justify-end gap-2">
        <button type="button" class="btn btn-outline" onclick={() => (dialog = '')}>Batal</button>
        <button class="btn btn-primary" disabled={busy}>Simpan</button>
      </div>
    </form>
  </dialog>
{:else if dialog === 'import'}
  <dialog {@attach modal} aria-labelledby="imp-title" class="m-auto w-[min(94vw,42rem)] rounded-2xl border border-slate-200 bg-white p-0 text-slate-800 shadow-2xl backdrop:bg-slate-950/40" onclose={() => (dialog = '')}>
    <div class="space-y-3 p-5">
      <div>
        <h2 id="imp-title" class="font-semibold">Impor karyawan</h2>
        <p class="text-sm text-slate-500">
          Kolom wajib: <code class="font-mono text-xs">employee_no</code>, <code class="font-mono text-xs">name</code>. Kolom lain sama dengan hasil Ekspor (baris 1 = header).
        </p>
      </div>
      {#if formError}<p class="rounded-xl border border-danger/40 bg-danger-soft px-4 py-2 text-sm text-danger" role="alert">{formError}</p>{/if}
      <div class="flex flex-wrap items-center gap-2">
        <label class="btn btn-outline cursor-pointer">
          <i class="icon-upload" aria-hidden="true"></i>Pilih berkas Excel (.xlsx)
          <input class="sr-only" type="file" accept=".xlsx,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" onchange={pickXLSX} />
        </label>
        {#if xlsx}<span class="text-sm">{xlsxName}</span><button class="btn btn-ghost btn-sm" onclick={() => { xlsx = ''; xlsxName = ''; report = null; }}>Hapus</button>{/if}
      </div>
      {#if !xlsx}
        <textarea class="input h-36 font-mono text-xs" aria-label="Data CSV" data-nofl placeholder="Atau tempel CSV di sini:&#10;employee_no,name,email,department_code,shift_name&#10;E001,Budi,budi@contoh.id,FARM,Reguler" bind:value={csv}></textarea>
      {/if}
      {#if report}
        <div class="max-h-48 overflow-y-auto rounded-xl border border-slate-200 bg-slate-50 p-3 text-sm" role="status">
          <p>Total baris: <b>{report.total}</b> · valid: <b>{report.valid}</b> · tersimpan: <b>{report.imported}</b></p>
          {#each report.errors as er (er.row)}<p class="mt-1 text-danger">Baris {er.row}: {er.fields.join(', ')}</p>{/each}
        </div>
      {/if}
      <div class="flex justify-end gap-2">
        <button class="btn btn-ghost" onclick={() => (dialog = '')}>Tutup</button>
        <button class="btn btn-outline" onclick={() => runImport(true)} disabled={busy || (!csv.trim() && !xlsx)}>Pratinjau</button>
        <button class="btn btn-primary" onclick={() => runImport(false)} disabled={busy || (!csv.trim() && !xlsx)}>Impor</button>
      </div>
    </div>
  </dialog>
{/if}
