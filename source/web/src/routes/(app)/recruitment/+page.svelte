<script lang="ts">
  import { ask } from '#lib/alerts.svelte.ts';
  import { onMount } from 'svelte';
  import { ApiError, api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';

  type Vacancy = {
    id: string;
    title: string;
    department_id: string | null;
    department_name: string;
    position_id: string | null;
    position_name: string;
    employment_status: string;
    description: string;
    headcount: number;
    status: string;
    opened_at: string;
    closed_at: string | null;
    applicant_count: number;
  };
  type Applicant = {
    id: string;
    vacancy_id: string;
    vacancy_title: string;
    name: string;
    email: string;
    phone: string;
    source: string;
    stage: string;
    applied_at: string;
    note: string;
    employee_id: string | null;
    employee_no: string;
  };
  type Ref = { id: string; name: string; is_active: boolean };

  const today = new Date().toISOString().slice(0, 10);
  const emptyVacancy = {
    title: '',
    department_id: '',
    position_id: '',
    employment_status: 'permanent',
    description: '',
    headcount: 1,
    status: 'open',
    opened_at: today,
    closed_at: ''
  };
  const emptyApplicant = { name: '', email: '', phone: '', source: '', stage: 'screening', applied_at: today, note: '' };

  const empLabels: Record<string, string> = {
    permanent: 'Tetap',
    contract: 'Kontrak',
    intern: 'Magang',
    daily: 'Harian'
  };
  const statusLabels: Record<string, string> = { draft: 'Draf', open: 'Dibuka', closed: 'Ditutup' };
  const stageLabels: Record<string, string> = {
    screening: 'Screening',
    interview: 'Wawancara',
    test: 'Tes',
    offered: 'Penawaran',
    hired: 'Diterima',
    rejected: 'Ditolak'
  };

  let vacancies = $state<Vacancy[]>([]);
  let applicants = $state<Applicant[]>([]);
  let departments = $state<Ref[]>([]);
  let positions = $state<Ref[]>([]);
  let loading = $state(true);
  let busy = $state(false);
  let error = $state('');
  let message = $state('');

  let vacForm = $state({ ...emptyVacancy });
  let editingVac = $state<string | null>(null);
  let selected = $state<string>('');
  let appForm = $state({ ...emptyApplicant });
  let appOpen = $state(false);
  let editingApp = $state<string | null>(null);
  let stageFilter = $state('');
  let hireFor = $state<Applicant | null>(null);
  let hireForm = $state({ employee_no: '', join_date: today });

  const canView = $derived(auth.can('recruitment', 'view'));
  const canCreate = $derived(auth.can('recruitment', 'create'));
  const canEdit = $derived(auth.can('recruitment', 'edit'));
  const canDelete = $derived(auth.can('recruitment', 'delete'));
  const currentVacancy = $derived(vacancies.find((v) => v.id === selected) ?? null);
  const filteredApplicants = $derived(
    stageFilter ? applicants.filter((a) => a.stage === stageFilter) : applicants
  );

  function fail(err: unknown, fallback: string): string {
    let msg = err instanceof ApiError ? err.message : fallback;
    if (err instanceof ApiError && err.details?.fields) {
      msg += ' ' + Object.entries(err.details.fields as Record<string, string>).map(([k, v]) => `${k}: ${v}`).join('; ');
    }
    return msg;
  }

  async function load() {
    loading = true;
    error = '';
    try {
      const [v, d, p] = await Promise.all([
        api<{ items: Vacancy[] }>('/api/v1/recruitment/vacancies'),
        api<{ items: Ref[] }>('/api/v1/departments'),
        api<{ items: Ref[] }>('/api/v1/positions')
      ]);
      vacancies = v.items;
      departments = d.items;
      positions = p.items;
      if (!selected && vacancies.length > 0) selected = vacancies[0].id;
      if (selected) await loadApplicants();
    } catch (err) {
      error = fail(err, 'Gagal memuat data rekrutmen.');
    } finally {
      loading = false;
    }
  }

  async function loadApplicants() {
    if (!selected) {
      applicants = [];
      return;
    }
    try {
      applicants = (await api<{ items: Applicant[] }>(`/api/v1/recruitment/applicants?vacancy_id=${selected}`)).items;
    } catch (err) {
      error = fail(err, 'Gagal memuat pelamar.');
    }
  }

  function selectVacancy(id: string) {
    selected = id;
    stageFilter = '';
    appOpen = false;
    editingApp = null;
    hireFor = null;
    error = '';
    message = '';
    loadApplicants();
  }

  function editVacancy(v: Vacancy) {
    editingVac = v.id;
    vacForm = {
      title: v.title,
      department_id: v.department_id ?? '',
      position_id: v.position_id ?? '',
      employment_status: v.employment_status,
      description: v.description,
      headcount: v.headcount,
      status: v.status,
      opened_at: v.opened_at,
      closed_at: v.closed_at ?? ''
    };
    error = '';
    message = '';
  }

  function resetVacancy() {
    editingVac = null;
    vacForm = { ...emptyVacancy };
  }

  async function saveVacancy() {
    busy = true;
    error = '';
    message = '';
    try {
      const body = {
        ...vacForm,
        department_id: vacForm.department_id || null,
        position_id: vacForm.position_id || null,
        headcount: Number(vacForm.headcount) || 1
      };
      const res = await api<Vacancy>(editingVac ? `/api/v1/recruitment/vacancies/${editingVac}` : '/api/v1/recruitment/vacancies', {
        method: editingVac ? 'PUT' : 'POST',
        body: JSON.stringify(body)
      });
      message = editingVac ? 'Lowongan diperbarui.' : 'Lowongan dibuat.';
      if (!editingVac) selected = res.id;
      resetVacancy();
      await load();
    } catch (err) {
      error = fail(err, 'Gagal menyimpan lowongan.');
    } finally {
      busy = false;
    }
  }

  async function removeVacancy(v: Vacancy) {
    if (!(await ask(`Hapus lowongan "${v.title}"?`))) return;
    busy = true;
    error = '';
    message = '';
    try {
      await api(`/api/v1/recruitment/vacancies/${v.id}`, { method: 'DELETE' });
      message = 'Lowongan dihapus.';
      if (selected === v.id) selected = '';
      await load();
    } catch (err) {
      error = fail(err, 'Gagal menghapus lowongan.');
    } finally {
      busy = false;
    }
  }

  function openCreateApplicant() {
    editingApp = null;
    hireFor = null;
    appOpen = true;
    appForm = { ...emptyApplicant };
    error = '';
    message = '';
  }

  function editApplicant(a: Applicant) {
    editingApp = a.id;
    hireFor = null;
    appOpen = true;
    appForm = {
      name: a.name,
      email: a.email,
      phone: a.phone,
      source: a.source,
      stage: a.stage,
      applied_at: a.applied_at,
      note: a.note
    };
    error = '';
    message = '';
  }

  async function saveApplicant() {
    if (!selected) return;
    busy = true;
    error = '';
    message = '';
    try {
      const body = editingApp
        ? { ...appForm }
        : { ...appForm, vacancy_id: selected };
      const res = await api<Applicant>(editingApp ? `/api/v1/recruitment/applicants/${editingApp}` : '/api/v1/recruitment/applicants', {
        method: editingApp ? 'PUT' : 'POST',
        body: JSON.stringify(body)
      });
      message = editingApp ? 'Data pelamar diperbarui.' : `Pelamar ${res.name} ditambahkan.`;
      appOpen = false;
      editingApp = null;
      await load();
    } catch (err) {
      error = fail(err, 'Gagal menyimpan pelamar.');
    } finally {
      busy = false;
    }
  }

  async function removeApplicant(a: Applicant) {
    if (!(await ask(`Hapus pelamar ${a.name}?`))) return;
    busy = true;
    error = '';
    message = '';
    try {
      await api(`/api/v1/recruitment/applicants/${a.id}`, { method: 'DELETE' });
      message = `Pelamar ${a.name} dihapus.`;
      await load();
    } catch (err) {
      error = fail(err, 'Gagal menghapus pelamar.');
    } finally {
      busy = false;
    }
  }

  function startHire(a: Applicant) {
    hireFor = a;
    appOpen = false;
    editingApp = null;
    hireForm = { employee_no: '', join_date: today };
    error = '';
    message = '';
  }

  async function submitHire() {
    if (!hireFor) return;
    busy = true;
    error = '';
    message = '';
    try {
      const res = await api<Applicant>(`/api/v1/recruitment/applicants/${hireFor.id}/hire`, {
        method: 'POST',
        body: JSON.stringify({ employee_no: hireForm.employee_no, join_date: hireForm.join_date })
      });
      message = `${res.name} diterima sebagai karyawan ${res.employee_no}. Data karyawan sudah dibuat.`;
      hireFor = null;
      await load();
    } catch (err) {
      error = fail(err, 'Gagal menerima pelamar.');
    } finally {
      busy = false;
    }
  }

  onMount(() => {
    if (canView) load();
    else loading = false;
  });
</script>

<div class="flex flex-wrap items-end justify-between gap-4">
  <div>
    <h1 class="text-2xl font-semibold">Rekrutmen</h1>
    <p class="mt-1 text-sm text-muted">
      Lowongan, pelamar, dan tahapan seleksi. Pelamar yang diterima langsung dibuat sebagai karyawan aktif.
    </p>
  </div>
  {#if canView && !loading}
    <div class="flex gap-6 text-right">
      <div>
        <p class="text-xs font-semibold text-muted">Lowongan dibuka</p>
        <p class="text-xl font-extrabold">{vacancies.filter((v) => v.status === 'open').length}</p>
      </div>
      <div>
        <p class="text-xs font-semibold text-muted">Pelamar lowongan ini</p>
        <p class="text-xl font-extrabold">{applicants.length}</p>
      </div>
    </div>
  {/if}
</div>

{#if loading}
  <p class="mt-6 text-sm text-muted">Memuat…</p>
{:else if !canView}
  <p class="mt-6 text-sm text-muted">Peran Anda tidak memiliki izin melihat data rekrutmen.</p>
{:else}
  {#if message}<p class="mt-4 text-sm text-success">{message}</p>{/if}
  {#if error}<p class="mt-4 rounded-xl border border-danger/40 bg-danger-soft px-4 py-3 text-sm text-danger">{error}</p>{/if}

  <h2 class="mt-6 text-sm font-bold tracking-tight">Lowongan</h2>
  {#if canCreate}
    <form class="card card-pad mt-3 grid gap-3 md:grid-cols-4" onsubmit={(e) => { e.preventDefault(); saveVacancy(); }}>
      <p class="card-title md:col-span-4">{editingVac ? 'Ubah lowongan' : 'Lowongan baru'}</p>
      <div class="md:col-span-2"><label class="label" for="rv-title">Judul lowongan</label><input class="input" id="rv-title" maxlength="150" bind:value={vacForm.title} required /></div>
      <div><label class="label" for="rv-dept">Departemen</label>
        <select class="input" id="rv-dept" bind:value={vacForm.department_id}>
          <option value="">Pilih…</option>
          {#each departments.filter((x) => x.is_active || x.id === vacForm.department_id) as d (d.id)}<option value={d.id}>{d.name}</option>{/each}
        </select>
      </div>
      <div><label class="label" for="rv-pos">Jabatan</label>
        <select class="input" id="rv-pos" bind:value={vacForm.position_id}>
          <option value="">Pilih…</option>
          {#each positions.filter((x) => x.is_active || x.id === vacForm.position_id) as p (p.id)}<option value={p.id}>{p.name}</option>{/each}
        </select>
      </div>
      <div><label class="label" for="rv-emp">Status kerja</label>
        <select class="input" id="rv-emp" bind:value={vacForm.employment_status}>
          {#each Object.entries(empLabels) as [k, v] (k)}<option value={k}>{v}</option>{/each}
        </select>
      </div>
      <div><label class="label" for="rv-count">Jumlah dibutuhkan</label><input class="input" id="rv-count" type="number" min="1" max="100" bind:value={vacForm.headcount} required /></div>
      <div><label class="label" for="rv-status">Status</label>
        <select class="input" id="rv-status" bind:value={vacForm.status}>
          {#each Object.entries(statusLabels) as [k, v] (k)}<option value={k}>{v}</option>{/each}
        </select>
      </div>
      <div><label class="label" for="rv-opened">Tanggal dibuka</label><input class="input" id="rv-opened" type="date" bind:value={vacForm.opened_at} required /></div>
      <div class="md:col-span-4"><label class="label" for="rv-desc">Deskripsi</label><textarea class="input min-h-20" id="rv-desc" maxlength="2000" bind:value={vacForm.description}></textarea></div>
      <div class="flex items-end gap-2 md:col-span-4">
        <button class="btn btn-primary" disabled={busy}>{editingVac ? 'Simpan perubahan' : 'Buat lowongan'}</button>
        {#if editingVac}<button type="button" class="btn btn-ghost" onclick={resetVacancy}>Batal</button>{/if}
      </div>
    </form>
  {/if}

  <div class="table-wrap mt-3">
    <table class="table">
      <thead>
        <tr><th>Judul</th><th>Departemen / jabatan</th><th>Status kerja</th><th>Dibutuhkan</th><th>Pelamar</th><th>Status</th>{#if canEdit || canDelete}<th></th>{/if}</tr>
      </thead>
      <tbody>
        {#each vacancies as v (v.id)}
          <tr class={selected === v.id ? 'bg-primary/5' : ''}>
            <td>
              <button class="text-left font-medium hover:text-primary" onclick={() => selectVacancy(v.id)}>{v.title}</button>
              <p class="text-xs text-muted">{v.opened_at}{v.closed_at ? ` – ${v.closed_at}` : ''}</p>
            </td>
            <td>{v.department_name || '—'}<p class="text-xs text-muted">{v.position_name || ''}</p></td>
            <td>{empLabels[v.employment_status] ?? v.employment_status}</td>
            <td>{v.headcount}</td>
            <td>{v.applicant_count}</td>
            <td><span class="badge {v.status === 'open' ? 'badge-success' : v.status === 'closed' ? 'badge-neutral' : 'badge-warning'}">{statusLabels[v.status] ?? v.status}</span></td>
            {#if canEdit || canDelete}
              <td class="whitespace-nowrap text-right">
                {#if canEdit}<button class="btn btn-ghost" onclick={() => editVacancy(v)}>Ubah</button>{/if}
                {#if canDelete}<button class="btn btn-ghost text-danger" disabled={busy} onclick={() => removeVacancy(v)}>Hapus</button>{/if}
              </td>
            {/if}
          </tr>
        {:else}
          <tr><td colspan="7" class="text-center text-sm text-muted">Belum ada lowongan.</td></tr>
        {/each}
      </tbody>
    </table>
  </div>

  {#if currentVacancy}
    <div class="mt-7 flex flex-wrap items-end justify-between gap-3">
      <div>
        <h2 class="text-sm font-bold tracking-tight">Pelamar · {currentVacancy.title}</h2>
        <p class="text-xs text-muted">{currentVacancy.department_name || 'Tanpa departemen'} · {currentVacancy.headcount} dibutuhkan</p>
      </div>
      <div class="flex gap-2">
        <select class="input" aria-label="Filter tahap" bind:value={stageFilter} onchange={() => (stageFilter = stageFilter)}>
          <option value="">Semua Tahap</option>
          {#each Object.entries(stageLabels) as [k, v] (k)}<option value={k}>{v}</option>{/each}
        </select>
        {#if canCreate}
          <button class="btn btn-primary" onclick={openCreateApplicant} disabled={currentVacancy.status !== 'open'}>Tambah pelamar</button>
        {/if}
      </div>
    </div>
    {#if currentVacancy.status !== 'open'}<p class="mt-2 text-xs text-muted">Lowongan tidak dibuka. Pelamar baru tidak bisa ditambahkan.</p>{/if}

    {#if appOpen && canCreate}
      <form class="card card-pad mt-3 grid gap-3 md:grid-cols-4" onsubmit={(e) => { e.preventDefault(); saveApplicant(); }}>
        <p class="card-title md:col-span-4">{editingApp ? 'Ubah pelamar' : 'Pelamar baru'}</p>
        <div><label class="label" for="ra-name">Nama</label><input class="input" id="ra-name" maxlength="150" bind:value={appForm.name} required /></div>
        <div><label class="label" for="ra-email">Email</label><input class="input" id="ra-email" type="email" maxlength="150" bind:value={appForm.email} /></div>
        <div><label class="label" for="ra-phone">Telepon</label><input class="input" id="ra-phone" maxlength="40" bind:value={appForm.phone} /></div>
        <div><label class="label" for="ra-source">Sumber</label><input class="input" id="ra-source" maxlength="60" placeholder="portal / referensi" bind:value={appForm.source} /></div>
        <div><label class="label" for="ra-stage">Tahap</label>
          <select class="input" id="ra-stage" bind:value={appForm.stage}>
            {#each Object.entries(stageLabels).filter(([k]) => k !== 'hired') as [k, v] (k)}<option value={k}>{v}</option>{/each}
          </select>
        </div>
        <div><label class="label" for="ra-date">Tanggal melamar</label><input class="input" id="ra-date" type="date" bind:value={appForm.applied_at} required /></div>
        <div class="md:col-span-2"><label class="label" for="ra-note">Catatan</label><input class="input" id="ra-note" maxlength="500" bind:value={appForm.note} /></div>
        <div class="flex items-end gap-2 md:col-span-4">
          <button class="btn btn-primary" disabled={busy}>{editingApp ? 'Simpan perubahan' : 'Tambah pelamar'}</button>
          <button type="button" class="btn btn-ghost" onclick={() => { appOpen = false; editingApp = null; }}>Batal</button>
        </div>
      </form>
    {/if}

    {#if hireFor && canCreate}
      <form class="card card-pad mt-3 grid gap-3 md:grid-cols-4" onsubmit={(e) => { e.preventDefault(); submitHire(); }}>
        <p class="card-title md:col-span-4">Terima {hireFor.name} sebagai karyawan</p>
        <p class="text-sm text-muted md:col-span-4">
          Data karyawan dibuat dari data pelamar dan lowongan. Lengkapi nomor karyawan dan tanggal bergabung.
        </p>
        <div><label class="label" for="rh-no">Nomor karyawan</label><input class="input" id="rh-no" maxlength="40" bind:value={hireForm.employee_no} required /></div>
        <div><label class="label" for="rh-date">Tanggal bergabung</label><input class="input" id="rh-date" type="date" bind:value={hireForm.join_date} required /></div>
        <div class="flex items-end gap-2 md:col-span-2">
          <button class="btn btn-primary" disabled={busy}>{busy ? 'Menyimpan…' : 'Terima & buat karyawan'}</button>
          <button type="button" class="btn btn-ghost" onclick={() => (hireFor = null)}>Batal</button>
        </div>
      </form>
    {/if}

    <div class="table-wrap mt-3">
      <table class="table">
        <thead>
          <tr><th>Pelamar</th><th>Tahap</th><th>Melamar</th><th>Sumber</th><th>Karyawan</th>{#if canEdit || canCreate || canDelete}<th></th>{/if}</tr>
        </thead>
        <tbody>
          {#each filteredApplicants as a (a.id)}
            <tr>
              <td>
                <p class="font-medium">{a.name}</p>
                <p class="text-xs text-muted">{a.email || '—'}{a.phone ? ` · ${a.phone}` : ''}</p>
                {#if a.note}<p class="mt-0.5 text-xs text-muted">{a.note}</p>{/if}
              </td>
              <td><span class="badge {a.stage === 'hired' ? 'badge-success' : a.stage === 'rejected' ? 'badge-danger' : a.stage === 'offered' ? 'badge-primary' : 'badge-warning'}">{stageLabels[a.stage] ?? a.stage}</span></td>
              <td class="whitespace-nowrap">{a.applied_at}</td>
              <td>{a.source || '—'}</td>
              <td>{a.employee_no || '—'}</td>
              {#if canEdit || canCreate || canDelete}
                <td class="whitespace-nowrap text-right">
                  {#if canEdit && a.stage !== 'hired'}<button class="btn btn-ghost" onclick={() => editApplicant(a)}>Ubah</button>{/if}
                  {#if canCreate && a.stage !== 'hired'}<button class="btn btn-ghost" disabled={busy} onclick={() => startHire(a)}>Terima</button>{/if}
                  {#if canDelete && a.stage !== 'hired'}<button class="btn btn-ghost text-danger" disabled={busy} onclick={() => removeApplicant(a)}>Hapus</button>{/if}
                </td>
              {/if}
            </tr>
          {:else}
            <tr><td colspan="6" class="text-center text-sm text-muted">Belum ada pelamar.</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
{/if}
