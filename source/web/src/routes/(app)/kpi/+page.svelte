<script lang="ts">
  import { onMount } from 'svelte';
  import { ApiError, api } from '#lib/api';
  import { auth } from '#lib/auth.svelte';

  type Indicator = {
    id: string;
    code: string;
    name: string;
    unit: string;
    weight: number;
    is_active: boolean;
  };
  type EvalItem = {
    id?: string;
    indicator_id: string | null;
    indicator_name: string;
    weight: number;
    score: number;
    note: string;
  };
  type Eval = {
    id: string;
    employee_id: string;
    employee_name: string;
    employee_no: string;
    period: string;
    total_score: number;
    grade: string;
    note: string;
    items?: EvalItem[];
  };
  type Employee = { id: string; name: string; employee_no: string };

  let indicators = $state<Indicator[]>([]);
  let evals = $state<Eval[]>([]);
  let employees = $state<Employee[]>([]);
  let loading = $state(true);
  let busy = $state(false);
  let error = $state('');
  let message = $state('');

  let indForm = $state({ code: '', name: '', unit: '', weight: 10, is_active: true });
  let editingInd = $state<string | null>(null);

  let evalOpen = $state(false);
  let evalEditing = $state<string | null>(null);
  let evalForm = $state({ employee_id: '', period: '', note: '', items: [] as EvalItem[] });
  let detail = $state<Eval | null>(null);
  let filterPeriod = $state('');
  let filterEmployee = $state('');

  const canView = $derived(auth.can('employees', 'view'));
  const canEdit = $derived(auth.can('employees', 'edit'));
  const canDelete = $derived(auth.can('employees', 'delete'));
  const filteredEvals = $derived(
    evals.filter(
      (e) =>
        (!filterPeriod.trim() || e.period.toLowerCase().includes(filterPeriod.trim().toLowerCase())) &&
        (!filterEmployee || e.employee_id === filterEmployee)
    )
  );

  function fail(err: unknown, fallback: string): string {
    let msg = err instanceof ApiError ? err.message : fallback;
    if (err instanceof ApiError && err.details?.fields) {
      msg += ' ' + Object.entries(err.details.fields as Record<string, string>).map(([k, v]) => `${k}: ${v}`).join('; ');
    }
    return msg;
  }

  function fmtScore(n: number): string {
    return Number(n).toFixed(2);
  }

  async function load() {
    loading = true;
    error = '';
    try {
      const [i, e, emp] = await Promise.all([
        api<{ items: Indicator[] }>('/api/v1/kpi/indicators'),
        api<{ items: Eval[] }>('/api/v1/kpi/evaluations'),
        api<{ items: Employee[] }>('/api/v1/employees?limit=200')
      ]);
      indicators = i.items;
      evals = e.items;
      employees = emp.items;
      if (!evalForm.employee_id && employees.length > 0) evalForm.employee_id = employees[0].id;
    } catch (err) {
      error = fail(err, 'Gagal memuat data KPI.');
    } finally {
      loading = false;
    }
  }

  // ---- Indikator ----
  function editIndicator(x: Indicator) {
    editingInd = x.id;
    indForm = { code: x.code, name: x.name, unit: x.unit, weight: x.weight, is_active: x.is_active };
    error = '';
    message = '';
  }

  function resetIndicator() {
    editingInd = null;
    indForm = { code: '', name: '', unit: '', weight: 10, is_active: true };
  }

  async function saveIndicator() {
    busy = true;
    error = '';
    message = '';
    try {
      await api(editingInd ? `/api/v1/kpi/indicators/${editingInd}` : '/api/v1/kpi/indicators', {
        method: editingInd ? 'PUT' : 'POST',
        body: JSON.stringify({ ...indForm, weight: Number(indForm.weight) || 1 })
      });
      message = editingInd ? 'Indikator diperbarui.' : 'Indikator ditambahkan.';
      resetIndicator();
      await load();
    } catch (err) {
      error = fail(err, 'Gagal menyimpan indikator.');
    } finally {
      busy = false;
    }
  }

  async function removeIndicator(x: Indicator) {
    if (!confirm(`Hapus indikator ${x.code} — ${x.name}?`)) return;
    busy = true;
    error = '';
    message = '';
    try {
      await api(`/api/v1/kpi/indicators/${x.id}`, { method: 'DELETE' });
      message = `Indikator ${x.name} dihapus.`;
      if (editingInd === x.id) resetIndicator();
      await load();
    } catch (err) {
      error = fail(err, 'Gagal menghapus indikator.');
    } finally {
      busy = false;
    }
  }

  // ---- Penilaian ----
  function openCreateEval() {
    evalEditing = null;
    detail = null;
    evalOpen = true;
    error = '';
    message = '';
    evalForm = {
      employee_id: employees[0]?.id ?? '',
      period: new Date().toISOString().slice(0, 7),
      note: '',
      items: indicators
        .filter((x) => x.is_active)
        .map((x) => ({ indicator_id: x.id, indicator_name: x.name, weight: x.weight, score: 0, note: '' }))
    };
  }

  async function openEditEval(ev: Eval) {
    busy = true;
    error = '';
    message = '';
    try {
      const d = await api<Eval>(`/api/v1/kpi/evaluations/${ev.id}`);
      detail = null;
      evalEditing = ev.id;
      evalOpen = true;
      evalForm = {
        employee_id: ev.employee_id,
        period: ev.period,
        note: d.note,
        items: (d.items ?? [])
          .filter((it) => it.indicator_id !== null)
          .map((it) => ({
            indicator_id: it.indicator_id as string,
            indicator_name: it.indicator_name,
            weight: it.weight,
            score: it.score,
            note: it.note
          }))
      };
    } catch (err) {
      error = fail(err, 'Gagal memuat penilaian.');
    } finally {
      busy = false;
    }
  }

  async function saveEval() {
    busy = true;
    error = '';
    message = '';
    try {
      const body: Record<string, unknown> = {
        note: evalForm.note,
        items: evalForm.items.map((it) => ({
          indicator_id: it.indicator_id,
          score: Number(it.score) || 0,
          note: it.note
        }))
      };
      if (!evalEditing) {
        body.employee_id = evalForm.employee_id;
        body.period = evalForm.period;
      }
      const res = await api<Eval>(evalEditing ? `/api/v1/kpi/evaluations/${evalEditing}` : '/api/v1/kpi/evaluations', {
        method: evalEditing ? 'PUT' : 'POST',
        body: JSON.stringify(body)
      });
      message = `Penilaian ${res.employee_name} periode ${res.period} disimpan (skor ${fmtScore(res.total_score)}, grade ${res.grade}).`;
      evalOpen = false;
      evalEditing = null;
      await load();
    } catch (err) {
      error = fail(err, 'Gagal menyimpan penilaian.');
    } finally {
      busy = false;
    }
  }

  async function viewEval(ev: Eval) {
    error = '';
    try {
      detail = await api<Eval>(`/api/v1/kpi/evaluations/${ev.id}`);
    } catch (err) {
      error = fail(err, 'Gagal memuat rincian penilaian.');
    }
  }

  async function removeEval(ev: Eval) {
    if (!confirm(`Hapus penilaian ${ev.employee_name} periode ${ev.period}?`)) return;
    busy = true;
    error = '';
    message = '';
    try {
      await api(`/api/v1/kpi/evaluations/${ev.id}`, { method: 'DELETE' });
      message = `Penilaian ${ev.employee_name} periode ${ev.period} dihapus.`;
      if (detail?.id === ev.id) detail = null;
      await load();
    } catch (err) {
      error = fail(err, 'Gagal menghapus penilaian.');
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
    <p class="text-xs font-semibold text-muted">HRIS / KPI</p>
    <h1 class="mt-1 text-2xl font-extrabold tracking-tight">KPI</h1>
    <p class="mt-1 text-sm text-muted">Indikator kinerja berbobot dan penilaian karyawan per periode. Nilai akhir = rata-rata berbobot; grade A ≥ 90, B ≥ 80, C ≥ 70, D &lt; 70.</p>
  </div>
  {#if canView && !loading}
    <div class="flex gap-6 text-right">
      <div>
        <p class="text-xs font-semibold text-muted">Indikator aktif</p>
        <p class="text-xl font-extrabold">{indicators.filter((x) => x.is_active).length}</p>
      </div>
      <div>
        <p class="text-xs font-semibold text-muted">Penilaian</p>
        <p class="text-xl font-extrabold">{evals.length}</p>
      </div>
    </div>
  {/if}
</div>

{#if loading}
  <p class="mt-6 text-sm text-muted">Memuat…</p>
{:else if !canView}
  <p class="mt-6 text-sm text-muted">Peran Anda tidak memiliki izin melihat data KPI.</p>
{:else}
  {#if message}<p class="mt-4 text-sm text-success">{message}</p>{/if}
  {#if error}<p class="mt-4 rounded-xl border border-danger/40 bg-danger-soft px-4 py-3 text-sm text-danger">{error}</p>{/if}

  <h2 class="mt-6 text-sm font-bold tracking-tight">Indikator KPI</h2>
  {#if canEdit}
    <form class="card card-pad mt-3 grid gap-3 md:grid-cols-5" onsubmit={(e) => { e.preventDefault(); saveIndicator(); }}>
      <p class="card-title md:col-span-5">{editingInd ? 'Ubah indikator' : 'Tambah indikator'}</p>
      <div><label class="label" for="ki-code">Kode</label><input class="input" id="ki-code" maxlength="30" placeholder="TEPAT" bind:value={indForm.code} required /></div>
      <div class="md:col-span-2"><label class="label" for="ki-name">Nama indikator</label><input class="input" id="ki-name" maxlength="100" placeholder="Ketepatan waktu" bind:value={indForm.name} required /></div>
      <div><label class="label" for="ki-unit">Satuan</label><input class="input" id="ki-unit" maxlength="20" placeholder="persen / unit" bind:value={indForm.unit} /></div>
      <div><label class="label" for="ki-weight">Bobot (1–100)</label><input class="input" id="ki-weight" type="number" min="1" max="100" step="1" bind:value={indForm.weight} required /></div>
      <label class="flex items-center gap-2 text-sm md:col-span-3">
        <input type="checkbox" bind:checked={indForm.is_active} /> Aktif (dipakai untuk penilaian baru)
      </label>
      <div class="flex items-end gap-2 md:col-span-2">
        <button class="btn btn-primary" disabled={busy}>{editingInd ? 'Simpan perubahan' : 'Tambah indikator'}</button>
        {#if editingInd}<button type="button" class="btn btn-ghost" onclick={resetIndicator}>Batal</button>{/if}
      </div>
    </form>
  {/if}
  <div class="table-wrap mt-3">
    <table class="table">
      <thead>
        <tr><th>Kode</th><th>Nama</th><th>Satuan</th><th>Bobot</th><th>Status</th>{#if canEdit || canDelete}<th></th>{/if}</tr>
      </thead>
      <tbody>
        {#each indicators as x (x.id)}
          <tr>
            <td class="font-mono text-xs font-medium">{x.code}</td>
            <td>{x.name}</td>
            <td>{x.unit || '—'}</td>
            <td>{x.weight}</td>
            <td><span class="badge {x.is_active ? 'badge-success' : 'badge-neutral'}">{x.is_active ? 'Aktif' : 'Nonaktif'}</span></td>
            {#if canEdit || canDelete}
              <td class="whitespace-nowrap text-right">
                {#if canEdit}<button class="btn btn-ghost" onclick={() => editIndicator(x)}>Ubah</button>{/if}
                {#if canDelete}<button class="btn btn-ghost text-danger" disabled={busy} onclick={() => removeIndicator(x)}>Hapus</button>{/if}
              </td>
            {/if}
          </tr>
        {:else}
          <tr><td colspan="6" class="text-center text-sm text-muted">Belum ada indikator KPI.</td></tr>
        {/each}
      </tbody>
    </table>
  </div>

  <div class="mt-7 flex flex-wrap items-end justify-between gap-3">
    <h2 class="text-sm font-bold tracking-tight">Penilaian KPI</h2>
    {#if canEdit}
      <button class="btn btn-primary" onclick={openCreateEval} disabled={indicators.filter((x) => x.is_active).length === 0 || employees.length === 0}>Buat penilaian</button>
    {/if}
  </div>

  {#if evalOpen && canEdit}
    <form class="card card-pad mt-3 grid gap-3" onsubmit={(e) => { e.preventDefault(); saveEval(); }}>
      <p class="card-title">{evalEditing ? 'Ubah penilaian' : 'Penilaian baru'}</p>
      <div class="grid gap-3 md:grid-cols-3">
        <div>
          <label class="label" for="ke-emp">Karyawan</label>
          <select class="input" id="ke-emp" bind:value={evalForm.employee_id} disabled={!!evalEditing} required>
            <option value="">— pilih karyawan —</option>
            {#each employees as e (e.id)}<option value={e.id}>{e.name} ({e.employee_no})</option>{/each}
          </select>
        </div>
        <div><label class="label" for="ke-period">Periode</label><input class="input" id="ke-period" maxlength="20" placeholder="2026-Q4 atau 2026-12" bind:value={evalForm.period} disabled={!!evalEditing} required /></div>
        <div><label class="label" for="ke-note">Catatan</label><input class="input" id="ke-note" maxlength="500" placeholder="Opsional" bind:value={evalForm.note} /></div>
      </div>
      <div class="table-wrap">
        <table class="table">
          <thead><tr><th>Indikator</th><th>Bobot</th><th>Skor (0–100)</th><th>Catatan</th></tr></thead>
          <tbody>
            {#each evalForm.items as it, i (it.indicator_id)}
              <tr>
                <td>{it.indicator_name}</td>
                <td>{it.weight}</td>
                <td><input class="input w-24" type="number" min="0" max="100" step="1" aria-label="Skor {it.indicator_name}" bind:value={it.score} required /></td>
                <td><input class="input" maxlength="200" placeholder="Opsional" aria-label="Catatan {it.indicator_name}" bind:value={it.note} /></td>
              </tr>
            {:else}
              <tr><td colspan="4" class="text-center text-sm text-muted">Tidak ada indikator aktif.</td></tr>
            {/each}
          </tbody>
        </table>
      </div>
      <div class="flex gap-2">
        <button class="btn btn-primary" disabled={busy || evalForm.items.length === 0}>{busy ? 'Menyimpan…' : 'Simpan penilaian'}</button>
        <button type="button" class="btn btn-ghost" onclick={() => { evalOpen = false; evalEditing = null; }}>Batal</button>
      </div>
    </form>
  {/if}

  {#if detail}
    <div class="card card-pad mt-3">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <p class="card-title">Rincian · {detail.employee_name} ({detail.employee_no}) · {detail.period}</p>
        <button class="btn btn-ghost" onclick={() => (detail = null)}>Tutup</button>
      </div>
      <p class="mt-1 text-sm text-muted">Skor akhir <b>{fmtScore(detail.total_score)}</b> · grade <b>{detail.grade}</b>{detail.note ? ` · ${detail.note}` : ''}</p>
      <div class="table-wrap mt-3">
        <table class="table">
          <thead><tr><th>Indikator</th><th>Bobot</th><th>Skor</th><th>Catatan</th></tr></thead>
          <tbody>
            {#each detail.items ?? [] as it (it.id)}
              <tr><td>{it.indicator_name}</td><td>{it.weight}</td><td>{it.score}</td><td>{it.note || '—'}</td></tr>
            {:else}
              <tr><td colspan="4" class="text-center text-sm text-muted">Tidak ada rincian.</td></tr>
            {/each}
          </tbody>
        </table>
      </div>
    </div>
  {/if}

  <form class="mt-3 flex flex-wrap items-end gap-3" onsubmit={(e) => { e.preventDefault(); load(); }}>
    <div>
      <label class="label" for="kf-period">Filter periode</label>
      <input class="input" id="kf-period" placeholder="2026-Q4" bind:value={filterPeriod} />
    </div>
    <div>
      <label class="label" for="kf-emp">Filter karyawan</label>
      <select class="input" id="kf-emp" bind:value={filterEmployee}>
        <option value="">Semua</option>
        {#each employees as e (e.id)}<option value={e.id}>{e.name}</option>{/each}
      </select>
    </div>
    <button class="btn btn-outline">Muat ulang</button>
  </form>

  <div class="table-wrap mt-3">
    <table class="table">
      <thead>
        <tr><th>Karyawan</th><th>Periode</th><th>Skor</th><th>Grade</th><th>Catatan</th>{#if canEdit || canDelete}<th></th>{/if}</tr>
      </thead>
      <tbody>
        {#each filteredEvals as ev (ev.id)}
          <tr>
            <td>
              <p class="font-medium">{ev.employee_name || 'Karyawan'}</p>
              <p class="text-xs text-muted">{ev.employee_no}</p>
            </td>
            <td class="whitespace-nowrap">{ev.period}</td>
            <td class="font-medium">{fmtScore(ev.total_score)}</td>
            <td><span class="badge {ev.grade === 'A' ? 'badge-success' : ev.grade === 'D' ? 'badge-danger' : 'badge-warning'}">{ev.grade}</span></td>
            <td>{ev.note || '—'}</td>
            {#if canEdit || canDelete}
              <td class="whitespace-nowrap text-right">
                <button class="btn btn-ghost" onclick={() => viewEval(ev)}>Lihat</button>
                {#if canEdit}<button class="btn btn-ghost" onclick={() => openEditEval(ev)}>Ubah</button>{/if}
                {#if canDelete}<button class="btn btn-ghost text-danger" disabled={busy} onclick={() => removeEval(ev)}>Hapus</button>{/if}
              </td>
            {/if}
          </tr>
        {:else}
          <tr><td colspan="6" class="text-center text-sm text-muted">Belum ada penilaian KPI.</td></tr>
        {/each}
      </tbody>
    </table>
  </div>
{/if}
