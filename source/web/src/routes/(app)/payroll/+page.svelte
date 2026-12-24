<script lang="ts">
  import { ask, askText } from '#lib/alerts.svelte.ts';
  import PayrollExtraLines from '#lib/PayrollExtraLines.svelte';
  import { onMount } from 'svelte';
  import { ApiError, api } from '#lib/api';
  import MoneyInput from '#lib/MoneyInput.svelte';
  import PayslipLayoutCard from '#lib/PayslipLayoutCard.svelte';
  import HonorariumCard from '#lib/HonorariumCard.svelte';
  import { auth } from '#lib/auth.svelte';
  import ApprovalSteps from '#lib/ApprovalSteps.svelte';
  import Icon from '#lib/Icon.svelte';
  import { API_BASE, getAccessToken } from '#lib/tokens';

  type Tab = 'runs' | 'salary' | 'components' | 'overtime' | 'advances' | 'bpjs' | 'slip' | 'honor';
  type BPJSSettings = { jkk_rate: number; kes_wage_cap: number; jp_wage_cap: number; min_wage: number; jp_max_age: number };

  type Employee = { id: string; name: string; employee_no: string; ptkp_status?: string; status: string };
  type Component = { id: string; code: string; name: string; type: string; is_fixed: boolean; is_taxable: boolean };
  type Run = {
    id: string; period: string; run_type: string; run_no: string; status: string;
    gross_total: number; deduction_total: number; pph_total: number; net_total: number;
    ias_status: string; ias_number: string | null; ias_error: string | null; item_count?: number;
    cancel_reason?: string; corrects_run_id: string | null; reversal_ias_status: string; reversal_ias_error: string | null;
  };
  type Breakdown = { code: string; name: string; kind: string; amount: number; note?: string };
  type Item = {
    id: string; employee_id: string; employee_name: string; base_salary: number; earnings_total: number;
    deductions_total: number; pph21: number; net_pay: number; ptkp_status: string; ter_category: string;
    ter_rate: number; slip_no: string | null; breakdown: Breakdown[];
  };
  type RunDetail = { run: Run; items: Item[] };
  type Overtime = { id: string; employee_name: string; date: string; hours: number; reason: string; status: string; amount: number };
  type Advance = { id: string; employee_name: string; amount: number; monthly_deduction: number; remaining: number; note: string; status: string; review_note?: string };

  let tab = $state<Tab>('runs');
  let loading = $state(true);
  let busy = $state(false);
  let error = $state('');
  let message = $state('');

  let employees = $state<Employee[]>([]);
  let components = $state<Component[]>([]);
  let runs = $state<Run[]>([]);
  let overtime = $state<Overtime[]>([]);
  let advances = $state<Advance[]>([]);
  let bpjs = $state<BPJSSettings>({ jkk_rate: 0.24, kes_wage_cap: 12000000, jp_wage_cap: 10547400, min_wage: 0, jp_max_age: 59 });
  let detail = $state<RunDetail | null>(null);

  let runForm = $state({ period: new Date().toISOString().slice(0, 7), run_type: 'monthly' });
  let compForm = $state({ code: '', name: '', type: 'earning', is_fixed: true, is_taxable: true });
  let otForm = $state({ employee_id: '', date: new Date().toISOString().slice(0, 10), hours: 1, reason: '' });
  let advForm = $state({ employee_id: '', amount: 1000000, monthly_deduction: 250000, note: '' });
  let salaryEmp = $state('');
  let salaryAmounts = $state<Record<string, number>>({});
  let salaryFamily = $state(0);

  const canView = $derived(auth.can('payroll', 'view'));
  const canCreate = $derived(auth.can('payroll', 'create'));
  const canEdit = $derived(auth.can('payroll', 'edit'));
  const canApprove = $derived(auth.can('payroll', 'approve'));
  // Lembur & kasbon punya izin sendiri: peran bisa hanya mengurus tab itu tanpa izin payroll.
  const canOtView = $derived(auth.can('overtime', 'view'));
  const canOtCreate = $derived(auth.can('overtime', 'create'));
  const canOtApprove = $derived(auth.can('overtime', 'approve'));
  const canAdvView = $derived(auth.can('cash_advances', 'view'));
  const canAdvCreate = $derived(auth.can('cash_advances', 'create'));
  const canAny = $derived(canView || canOtView || canAdvView);

  const allTabs: { id: Tab; label: string; perm: string }[] = [
    { id: 'runs', label: 'Payroll', perm: 'payroll' },
    { id: 'salary', label: 'Gaji Karyawan', perm: 'payroll' },
    { id: 'components', label: 'Komponen', perm: 'payroll' },
    { id: 'overtime', label: 'Lembur', perm: 'overtime' },
    { id: 'advances', label: 'Kasbon', perm: 'cash_advances' },
    { id: 'bpjs', label: 'BPJS', perm: 'payroll' },
    { id: 'slip', label: 'Slip PDF', perm: 'payroll' },
    { id: 'honor', label: 'Honorarium', perm: 'payroll' }
  ];
  const tabs = $derived(allTabs.filter((t) => auth.can(t.perm, 'view')));

  const jkkRates = [0.24, 0.54, 0.89, 1.27, 1.74];

  function rp(n: number | null | undefined): string {
    return 'Rp ' + (n ?? 0).toLocaleString('id-ID');
  }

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
      const none = <T,>(v: T) => Promise.resolve(v);
      const [e, c, r, o, a, b] = await Promise.all([
        api<{ items: Employee[] }>('/api/v1/employees?status=active&limit=200').catch(() => ({ items: [] as Employee[] })),
        canView ? api<{ items: Component[] }>('/api/v1/payroll-components') : none({ items: [] as Component[] }),
        canView ? api<{ items: Run[] }>('/api/v1/payroll-runs') : none({ items: [] as Run[] }),
        canOtView ? api<{ items: Overtime[] }>('/api/v1/overtime-requests') : none({ items: [] as Overtime[] }),
        canAdvView ? api<{ items: Advance[] }>('/api/v1/cash-advances') : none({ items: [] as Advance[] }),
        canView ? api<BPJSSettings>('/api/v1/payroll/bpjs-settings') : none(null)
      ]);
      employees = e.items;
      components = c.items;
      runs = r.items;
      overtime = o.items;
      advances = a.items;
      if (b) bpjs = b;
      if (!salaryEmp && employees.length > 0) salaryEmp = employees[0].id;
    } catch (err) {
      error = fail(err, 'Gagal memuat data payroll.');
    } finally {
      loading = false;
    }
  }

  async function act(fn: () => Promise<void>, okMsg?: string) {
    busy = true;
    error = '';
    message = '';
    try {
      await fn();
      if (okMsg) message = okMsg;
    } catch (err) {
      error = fail(err, 'Operasi gagal.');
    } finally {
      busy = false;
    }
  }

  async function openRun(id: string) {
    await act(async () => {
      detail = await api<RunDetail>(`/api/v1/payroll-runs/${id}`);
    });
  }

  function createRun() {
    return act(async () => {
      const r = await api<Run>('/api/v1/payroll-runs', { method: 'POST', body: JSON.stringify(runForm) });
      await load();
      await openRun(r.id);
    }, 'Periode payroll dibuat (draft). Klik Hitung untuk menghitung gaji.');
  }

  function calcRun(id: string) {
    return act(async () => {
      detail = await api<RunDetail>(`/api/v1/payroll-runs/${id}/calculate`, { method: 'POST' });
      await load();
      await openRun(id);
    }, 'Perhitungan selesai. Periksa pratinjau lalu finalisasi.');
  }

  async function finalizeRun(id: string) {
    if (!(await ask('Finalisasi payroll? Setelah final, data terkunci dan slip gaji terbit.'))) return;
    return act(async () => {
      detail = await api<RunDetail>(`/api/v1/payroll-runs/${id}/finalize`, { method: 'POST' });
      await load();
    }, 'Payroll difinalisasi. Slip gaji sudah tersedia di ESS.');
  }

  function postIAS(id: string) {
    return act(async () => {
      await api(`/api/v1/payroll-runs/${id}/post-to-ias`, { method: 'POST' });
      await load();
      await openRun(id);
    }, 'Jurnal payroll terkirim ke IAS (status draf).');
  }

  async function cancelRun(r: Run) {
    const reason = await askText(`Batalkan payroll ${r.period} ${r.run_no}? Kasbon & reimbursement dikembalikan, slip ditarik${r.ias_status === 'none' || !auth.iasOn ? '' : ', dan jurnal balik dikirim ke IAS'}.`, 'Alasan pembatalan');
    if (!reason?.trim()) return;
    const recreate = await ask('Buat run koreksi (draft) untuk periode yang sama sekarang?');
    return act(async () => {
      const res = await api<{ correction: Run | null }>(`/api/v1/payroll-runs/${r.id}/cancel`, { method: 'POST', body: JSON.stringify({ reason, recreate }) });
      await load();
      if (res.correction) await openRun(res.correction.id);
    }, recreate ? 'Payroll dibatalkan; run koreksi dibuat. Klik Hitung lalu Finalisasi.' : 'Payroll dibatalkan.');
  }

  function retryReversal(id: string) {
    return act(async () => {
      await api(`/api/v1/payroll-runs/${id}/retry-reversal`, { method: 'POST' });
      await load();
    }, 'Jurnal balik terkirim ke IAS.');
  }

  function refreshIAS(id: string) {
    return act(async () => {
      await api(`/api/v1/payroll-runs/${id}/refresh-ias`, { method: 'POST' });
      await load();
      await openRun(id);
    }, 'Status jurnal IAS diperbarui.');
  }

  async function loadSalary() {
    if (!salaryEmp) return;
    error = '';
    try {
      const res = await api<{ items: { component_id: string; amount: number }[]; bpjs_family_extra: number }>(`/api/v1/employees/${salaryEmp}/salary`);
      salaryFamily = res.bpjs_family_extra ?? 0;
      const next: Record<string, number> = {};
      for (const c of components) next[c.id] = 0;
      for (const it of res.items) next[it.component_id] = it.amount;
      salaryAmounts = next;
    } catch (err) {
      error = fail(err, 'Gagal memuat gaji karyawan.');
    }
  }

  function saveSalary() {
    return act(async () => {
      const items = components
        .filter((c) => (salaryAmounts[c.id] ?? 0) > 0)
        .map((c) => ({ component_id: c.id, amount: Number(salaryAmounts[c.id]) || 0 }));
      await api(`/api/v1/employees/${salaryEmp}/salary`, { method: 'PUT', body: JSON.stringify({ items, bpjs_family_extra: Number(salaryFamily) || 0 }) });
    }, 'Komponen gaji karyawan disimpan.');
  }

  function createComponent() {
    return act(async () => {
      await api('/api/v1/payroll-components', { method: 'POST', body: JSON.stringify(compForm) });
      compForm = { ...compForm, code: '', name: '' };
      await load();
    }, 'Komponen gaji ditambahkan.');
  }

  function createOvertime() {
    return act(async () => {
      await api('/api/v1/overtime-requests', { method: 'POST', body: JSON.stringify({ ...otForm, hours: Number(otForm.hours) }) });
      otForm = { ...otForm, reason: '', hours: 1 };
      await load();
    }, 'Pengajuan lembur dibuat.');
  }

  function reviewOvertime(id: string, approve: boolean) {
    return act(async () => {
      const res = await api<{ status: string }>(`/api/v1/overtime-requests/${id}/${approve ? 'approve' : 'reject'}`, { method: 'POST' });
      await load();
      message = res.status === 'pending' ? 'Tahap disetujui; menunggu persetujuan tahap berikutnya.' : approve ? 'Lembur disetujui dan upah dihitung.' : 'Lembur ditolak.';
    });
  }

  function createAdvance() {
    return act(async () => {
      await api('/api/v1/cash-advances', {
        method: 'POST',
        body: JSON.stringify({ ...advForm, amount: Number(advForm.amount), monthly_deduction: Number(advForm.monthly_deduction) })
      });
      advForm = { ...advForm, note: '' };
      await load();
    }, 'Kasbon karyawan dicatat. Cicilan dipotong otomatis di payroll.');
  }

  function reviewAdvance(id: string, approve: boolean) {
    return act(async () => {
      await api(`/api/v1/cash-advances/${id}/${approve ? 'approve' : 'reject'}`, { method: 'POST' });
      await load();
    }, approve ? 'Keputusan kasbon disimpan. Bila tahap terakhir, kasbon aktif dan dipotong di payroll berikutnya.' : 'Kasbon ditolak.');
  }

  const advStatus: Record<string, [string, string]> = {
    pending: ['Menunggu', 'badge-warning'],
    active: ['Aktif', 'badge-primary'],
    paid: ['Lunas', 'badge-success'],
    rejected: ['Ditolak', 'badge-danger'],
    cancelled: ['Batal', 'badge-neutral']
  };

  function saveBPJS() {
    return act(async () => {
      bpjs = await api<BPJSSettings>('/api/v1/payroll/bpjs-settings', {
        method: 'PUT',
        body: JSON.stringify({
          jkk_rate: Number(bpjs.jkk_rate), kes_wage_cap: Number(bpjs.kes_wage_cap), jp_wage_cap: Number(bpjs.jp_wage_cap),
          min_wage: Number(bpjs.min_wage) || 0, jp_max_age: Number(bpjs.jp_max_age)
        })
      });
    }, 'Parameter BPJS disimpan. Hitung ulang payroll draf agar iuran terbaru dipakai.');
  }

  async function downloadPayslip(id: string) {
    error = '';
    try {
      const res = await fetch(`${API_BASE}/api/v1/payslips/${id}/pdf`, {
        headers: { Authorization: `Bearer ${getAccessToken() ?? ''}` }
      });
      if (!res.ok) throw new Error('Gagal mengunduh slip.');
      const blob = await res.blob();
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = `slip-gaji-${id.slice(0, 8)}.pdf`;
      a.click();
      URL.revokeObjectURL(url);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Gagal mengunduh slip.';
    }
  }

  const iasLabel: Record<string, string> = {
    none: 'Belum dikirim', draft: 'Draf di IAS', posted: 'Terposting', reversed: 'Dibalik', failed: 'Gagal kirim'
  };

  async function downloadTransfer(id: string, runNo: string, format: 'csv' | 'xlsx') {
    error = '';
    try {
      const res = await fetch(`${API_BASE}/api/v1/payroll-runs/${id}/bank-transfer?format=${format}`, {
        headers: { Authorization: `Bearer ${getAccessToken() ?? ''}` }
      });
      if (!res.ok) throw new Error('Gagal mengunduh transfer bank. Pastikan payroll sudah final.');
      const blob = await res.blob();
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = `transfer-bank-${runNo}.${format}`;
      a.click();
      URL.revokeObjectURL(url);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Gagal mengunduh transfer bank.';
    }
  }

  onMount(() => {
    if (!tabs.some((t) => t.id === tab) && tabs.length > 0) tab = tabs[0].id;
    if (canAny) load();
    else loading = false;
  });

  $effect(() => {
    if (tab === 'salary' && salaryEmp && canView) loadSalary();
  });
</script>

<div class="flex flex-wrap items-end justify-between gap-4">
  <div>
    <h1 class="text-2xl font-semibold">Payroll</h1>
    <p class="mt-1 text-sm text-muted">Hitung gaji dari absensi, PPh 21 TER/Pasal 17, lembur, kasbon, THR, dan slip gaji.{#if auth.iasOn}{' '}Jurnalnya dikirim ke IAS; mapping akun diatur di <a class="text-primary underline" href="/settings/ias#ias-mapping">Pengaturan → Integrasi IAS</a>.{/if}</p>
  </div>
</div>

<div class="mt-5 tabs-bar">
  {#each tabs as t (t.id)}
    <button class="tab {tab === t.id ? 'active' : ''}" onclick={() => (tab = t.id)}>{t.label}</button>
  {/each}
</div>

{#if loading}
  <p class="mt-6 text-sm text-muted">Memuat…</p>
{:else if !canAny}
  <p class="mt-6 text-sm text-muted">Peran Anda tidak memiliki izin melihat data payroll, lembur, atau kasbon.</p>
{:else}
  {#if message}<p class="mt-4 text-sm text-success">{message}</p>{/if}
  {#if error}<p class="mt-4 rounded-xl border border-danger/40 bg-danger-soft px-4 py-3 text-sm text-danger">{error}</p>{/if}

  {#if tab === 'runs'}
    {#if canCreate}
      <form class="card card-pad mt-4 grid gap-3 md:grid-cols-4" onsubmit={(e) => { e.preventDefault(); createRun(); }}>
        <div><label class="label" for="pr-period">Periode</label><input class="input" id="pr-period" type="month" bind:value={runForm.period} required /></div>
        <div>
          <label class="label" for="pr-type">Jenis</label>
          <select class="input" id="pr-type" bind:value={runForm.run_type}>
            <option value="monthly">Bulanan</option>
            <option value="thr">THR</option>
            <option value="extra">Slip tambahan (bonus/rapel/sisa cuti)</option>
          </select>
        </div>
        <div class="flex items-end md:col-span-2"><button class="btn btn-primary" disabled={busy}><Icon name="plus" /> Buat periode payroll</button></div>
      </form>
    {/if}
    <div class="table-wrap mt-4">
      <table class="table">
        <thead><tr><th>Periode</th><th>Jenis</th><th>Status</th><th>Karyawan</th><th>Bruto</th><th>Potongan</th><th>PPh 21</th><th>Bersih</th>{#if auth.iasOn}<th>IAS</th>{/if}<th>Aksi</th></tr></thead>
        <tbody>
          {#each runs as r (r.id)}
            <tr>
              <td class="font-mono text-xs">{r.period}<br /><span class="text-muted">{r.run_no}</span></td>
              <td>{r.run_type === 'thr' ? 'THR' : r.run_type === 'extra' ? 'Tambahan' : 'Bulanan'}</td>
              <td>
                <span class="badge {r.status === 'finalized' ? 'badge-success' : r.status === 'cancelled' ? 'badge-danger' : 'badge-neutral'}">{r.status === 'finalized' ? 'Final' : r.status === 'cancelled' ? 'Batal' : 'Draft'}</span>
                {#if r.corrects_run_id}<br /><span class="text-xs text-muted">Koreksi</span>{/if}
                {#if r.cancel_reason}<br /><span class="text-xs text-muted" title="Alasan pembatalan">{r.cancel_reason}</span>{/if}
              </td>
              <td>{r.item_count ?? 0}</td>
              <td>{rp(r.gross_total)}</td>
              <td>{rp(r.deduction_total)}</td>
              <td>{rp(r.pph_total)}</td>
              <td class="font-semibold">{rp(r.net_total)}</td>
              {#if auth.iasOn}<td>
                <span class="badge {r.ias_status === 'posted' ? 'badge-success' : r.ias_status === 'failed' ? 'badge-danger' : 'badge-neutral'}">{iasLabel[r.ias_status] ?? r.ias_status}</span>
                {#if r.ias_number}<br /><span class="text-xs text-muted">{r.ias_number}</span>{/if}
                {#if r.ias_error}<br /><span class="text-xs text-danger">{r.ias_error}</span>{/if}
                {#if r.status === 'cancelled' && r.reversal_ias_status !== 'none'}<br /><span class="text-xs {r.reversal_ias_status === 'failed' ? 'text-danger' : 'text-muted'}">Jurnal balik: {iasLabel[r.reversal_ias_status] ?? r.reversal_ias_status}{r.reversal_ias_error ? ` (${r.reversal_ias_error})` : ''}</span>{/if}
              </td>{/if}
              <td class="space-x-1 whitespace-nowrap">
                {#if r.status === 'draft' && canEdit}
                  <button class="btn btn-outline" onclick={() => calcRun(r.id)} disabled={busy}>Hitung</button>
                {/if}
                {#if r.status === 'draft' && canApprove && r.item_count}
                  <button class="btn btn-primary" onclick={() => finalizeRun(r.id)} disabled={busy}>Finalisasi</button>
                {/if}
                {#if auth.iasOn && r.status === 'finalized' && canApprove && r.ias_status !== 'posted' && r.ias_status !== 'reversed'}
                  <button class="btn btn-outline" onclick={() => postIAS(r.id)} disabled={busy}>Kirim ke IAS</button>
                {/if}
                {#if auth.iasOn && r.ias_status !== 'none' && canView}
                  <button class="btn btn-ghost" onclick={() => refreshIAS(r.id)} disabled={busy}>Cek status IAS</button>
                {/if}
                {#if r.status === 'finalized' && canApprove}
                  <button class="btn btn-ghost text-danger" onclick={() => cancelRun(r)} disabled={busy} title="Batalkan payroll final dan buat run koreksi">Batalkan</button>
                {/if}
                {#if auth.iasOn && r.status === 'cancelled' && r.reversal_ias_status === 'failed' && canApprove}
                  <button class="btn btn-outline" onclick={() => retryReversal(r.id)} disabled={busy}>Kirim jurnal balik</button>
                {/if}
                {#if r.status === 'finalized' && canView}
                  <button class="btn btn-outline" onclick={() => downloadTransfer(r.id, r.run_no, 'csv')} disabled={busy} title="Ekspor daftar transfer gaji (CSV)">Transfer CSV</button>
                  <button class="btn btn-ghost" onclick={() => downloadTransfer(r.id, r.run_no, 'xlsx')} disabled={busy} title="Ekspor daftar transfer gaji (Excel)">Excel</button>
                {/if}
                <button class="btn btn-ghost" onclick={() => openRun(r.id)} disabled={busy}>Lihat</button>
              </td>
            </tr>
          {:else}
            <tr><td colspan={auth.iasOn ? 10 : 9} class="text-center text-muted">Belum ada periode payroll.</td></tr>
          {/each}
        </tbody>
      </table>
    </div>

    {#if detail}
      <div class="card card-pad mt-5">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <p class="card-title">Rincian {detail.run.period} · {detail.run.run_no} ({detail.run.status === 'finalized' ? 'Final' : detail.run.status === 'cancelled' ? 'Batal' : 'Draft'})</p>
          <button class="btn btn-ghost" onclick={() => (detail = null)}>Tutup</button>
        </div>
        {#if detail.run.run_type === 'extra'}
          {#key detail.run.id}
            <PayrollExtraLines runId={detail.run.id} draft={detail.run.status === 'draft' && canEdit} />
          {/key}
        {/if}
        <div class="table-wrap mt-3">
          <table class="table">
            <thead><tr><th>Karyawan</th><th>PTKP / TER</th><th>Bruto</th><th>Potongan</th><th>PPh 21</th><th>Bersih</th><th>Slip</th></tr></thead>
            <tbody>
              {#each detail.items as it (it.id)}
                <tr>
                  <td>
                    <p class="font-medium">{it.employee_name}</p>
                    <p class="text-xs text-muted">{it.slip_no ?? '—'}</p>
                  </td>
                  <td>{it.ptkp_status} / {it.ter_category} ({it.ter_rate}%)</td>
                  <td>{rp(it.earnings_total)}</td>
                  <td>{rp(it.deductions_total)}</td>
                  <td>{rp(it.pph21)}</td>
                  <td class="font-semibold">{rp(it.net_pay)}</td>
                  <td>
                    {#if it.slip_no}
                      <button class="btn btn-ghost" onclick={() => downloadPayslip(it.id)}>Unduh PDF</button>
                    {:else}
                      <span class="text-xs text-muted">Draft</span>
                    {/if}
                  </td>
                </tr>
                <tr>
                  <td colspan="7" class="bg-surface-2 text-xs text-muted">
                    {#each it.breakdown as b, i (i)}
                      <span class="mr-3">{b.name}: {rp(b.amount)}{b.note ? ` (${b.note})` : ''}</span>
                    {/each}
                    <span>PPh 21: {rp(it.pph21)}</span>
                  </td>
                </tr>
              {:else}
                <tr><td colspan="7" class="text-center text-muted">Belum dihitung. Klik Hitung pada periode ini.</td></tr>
              {/each}
            </tbody>
          </table>
        </div>
      </div>
    {/if}

  {:else if tab === 'salary'}
    <div class="card card-pad mt-4">
      <div class="flex flex-wrap items-end gap-3">
        <div class="min-w-64">
          <label class="label" for="sal-emp">Karyawan</label>
          <select class="input" id="sal-emp" bind:value={salaryEmp}>
            {#each employees as e (e.id)}<option value={e.id}>{e.name} ({e.employee_no})</option>{/each}
          </select>
        </div>
        <p class="pb-2 text-xs text-muted">Status PTKP karyawan diatur di menu Karyawan. Nominal dalam rupiah per bulan.</p>
      </div>
      {#if components.length > 0}
        <div class="mt-4 grid gap-3 md:grid-cols-3">
          {#each components.filter((c) => c.type === 'earning') as c (c.id)}
            <div>
              <label class="label" for={`sal-${c.id}`}>{c.name} <span class="text-muted">({c.code})</span></label>
              <MoneyInput class="input" id={`sal-${c.id}`} bind:value={() => salaryAmounts[c.id] ?? 0, (v) => (salaryAmounts[c.id] = v ?? 0)} />
            </div>
          {/each}
          {#each components.filter((c) => c.type === 'deduction' && c.is_fixed) as c (c.id)}
            <div>
              <label class="label" for={`sal-${c.id}`}>{c.name} <span class="text-muted">({c.code})</span></label>
              <MoneyInput class="input" id={`sal-${c.id}`} bind:value={() => salaryAmounts[c.id] ?? 0, (v) => (salaryAmounts[c.id] = v ?? 0)} />
            </div>
          {/each}
          <div>
            <label class="label" for="sal-family">Anggota keluarga tambahan BPJS Kesehatan</label>
            <input class="input" id="sal-family" type="number" min="0" max="10" step="1" bind:value={salaryFamily} />
            <p class="mt-1 text-xs text-muted">Di luar 5 tanggungan; iuran 1% per orang dipotong dari gaji.</p>
          </div>
        </div>
        {#if canEdit}
          <button class="btn btn-primary mt-4" onclick={saveSalary} disabled={busy || !salaryEmp}>Simpan komponen gaji</button>
        {/if}
      {:else}
        <p class="mt-4 text-sm text-muted">Belum ada komponen gaji. Tambahkan di tab Komponen.</p>
      {/if}
    </div>

  {:else if tab === 'components'}
    {#if canEdit}
      <form class="card card-pad mt-4 grid gap-3 md:grid-cols-6" onsubmit={(e) => { e.preventDefault(); createComponent(); }}>
        <div><label class="label" for="c-code">Kode</label><input class="input" id="c-code" bind:value={compForm.code} placeholder="TJ" required /></div>
        <div class="md:col-span-2"><label class="label" for="c-name">Nama komponen</label><input class="input" id="c-name" bind:value={compForm.name} placeholder="Tunjangan Transport" required /></div>
        <div>
          <label class="label" for="c-type">Jenis</label>
          <select class="input" id="c-type" bind:value={compForm.type}>
            <option value="earning">Pendapatan</option>
            <option value="deduction">Potongan</option>
          </select>
        </div>
        <div class="flex items-end gap-3 text-sm">
          <label class="flex items-center gap-1"><input type="checkbox" bind:checked={compForm.is_fixed} /> Tetap</label>
          <label class="flex items-center gap-1"><input type="checkbox" bind:checked={compForm.is_taxable} /> Kena pajak</label>
        </div>
        <div class="flex items-end"><button class="btn btn-primary w-full" disabled={busy}>Tambah</button></div>
      </form>
    {/if}
    <div class="table-wrap mt-4">
      <table class="table">
        <thead><tr><th>Kode</th><th>Nama</th><th>Jenis</th><th>Tetap</th><th>Kena pajak</th></tr></thead>
        <tbody>
          {#each components as c (c.id)}
            <tr>
              <td class="font-mono text-xs">{c.code}</td>
              <td class="font-medium">{c.name}</td>
              <td>{c.type === 'earning' ? 'Pendapatan' : 'Potongan'}</td>
              <td>{c.is_fixed ? 'Ya' : 'Tidak'}</td>
              <td>{c.is_taxable ? 'Ya' : 'Tidak'}</td>
            </tr>
          {:else}
            <tr><td colspan="5" class="text-center text-muted">Belum ada komponen.</td></tr>
          {/each}
        </tbody>
      </table>
    </div>

  {:else if tab === 'overtime'}
    {#if canOtCreate}
      <form class="card card-pad mt-4 grid gap-3 md:grid-cols-5" onsubmit={(e) => { e.preventDefault(); createOvertime(); }}>
        <div>
          <label class="label" for="ot-emp">Karyawan</label>
          <select class="input" id="ot-emp" bind:value={otForm.employee_id} required>
            <option value="">Pilih…</option>
            {#each employees as e (e.id)}<option value={e.id}>{e.name}</option>{/each}
          </select>
        </div>
        <div><label class="label" for="ot-date">Tanggal</label><input class="input" id="ot-date" type="date" bind:value={otForm.date} required /></div>
        <div><label class="label" for="ot-hours">Jam lembur</label><input class="input" id="ot-hours" type="number" min="0.5" max="24" step="0.5" bind:value={otForm.hours} required /></div>
        <div><label class="label" for="ot-reason">Alasan/pekerjaan</label><input class="input" id="ot-reason" bind:value={otForm.reason} required /></div>
        <div class="flex items-end"><button class="btn btn-primary w-full" disabled={busy}>Ajukan lembur</button></div>
      </form>
      <p class="mt-2 text-xs text-muted">Upah lembur dihitung UU: jam pertama 1,5×, jam berikutnya 2× upah sejam (gaji pokok ÷ 173).</p>
    {/if}
    <div class="table-wrap mt-4">
      <table class="table">
        <thead><tr><th>Karyawan</th><th>Tanggal</th><th>Jam</th><th>Alasan</th><th>Upah</th><th>Status</th><th>Aksi</th></tr></thead>
        <tbody>
          {#each overtime as o (o.id)}
            <tr>
              <td class="font-medium">{o.employee_name}</td>
              <td>{o.date}</td>
              <td>{o.hours}</td>
              <td>{o.reason}</td>
              <td>{rp(o.amount)}</td>
              <td><span class="badge {o.status === 'approved' ? 'badge-success' : o.status === 'rejected' ? 'badge-danger' : 'badge-neutral'}">{o.status}</span><ApprovalSteps type="overtime" id={o.id} /></td>
              <td class="space-x-1 whitespace-nowrap">
                {#if o.status === 'pending' && canOtApprove}
                  <button class="btn btn-primary" onclick={() => reviewOvertime(o.id, true)} disabled={busy}>Setujui</button>
                  <button class="btn btn-ghost" onclick={() => reviewOvertime(o.id, false)} disabled={busy}>Tolak</button>
                {/if}
              </td>
            </tr>
          {:else}
            <tr><td colspan="7" class="text-center text-muted">Belum ada pengajuan lembur.</td></tr>
          {/each}
        </tbody>
      </table>
    </div>

  {:else if tab === 'advances'}
    {#if canAdvCreate}
      <form class="card card-pad mt-4 grid gap-3 md:grid-cols-5" onsubmit={(e) => { e.preventDefault(); createAdvance(); }}>
        <div>
          <label class="label" for="adv-emp">Karyawan</label>
          <select class="input" id="adv-emp" bind:value={advForm.employee_id} required>
            <option value="">Pilih…</option>
            {#each employees as e (e.id)}<option value={e.id}>{e.name}</option>{/each}
          </select>
        </div>
        <div><label class="label" for="adv-amount">Jumlah kasbon</label><MoneyInput class="input" id="adv-amount" bind:value={advForm.amount} required /></div>
        <div><label class="label" for="adv-monthly">Cicilan per bulan</label><MoneyInput class="input" id="adv-monthly" bind:value={advForm.monthly_deduction} required /></div>
        <div><label class="label" for="adv-note">Catatan</label><input class="input" id="adv-note" bind:value={advForm.note} /></div>
        <div class="flex items-end"><button class="btn btn-primary w-full" disabled={busy}>Catat kasbon</button></div>
      </form>
    {/if}
    <div class="table-wrap mt-4">
      <table class="table">
        <thead><tr><th>Karyawan</th><th>Kasbon</th><th>Cicilan/bln</th><th>Sisa</th><th>Catatan</th><th>Status</th><th>Aksi</th></tr></thead>
        <tbody>
          {#each advances as a (a.id)}
            <tr>
              <td class="font-medium">{a.employee_name}</td>
              <td>{rp(a.amount)}</td>
              <td>{rp(a.monthly_deduction)}</td>
              <td class="font-semibold">{rp(a.remaining)}</td>
              <td>{a.note || '—'}{a.review_note ? ` · ${a.review_note}` : ''}</td>
              <td><span class="badge {advStatus[a.status]?.[1] ?? 'badge-neutral'}">{advStatus[a.status]?.[0] ?? a.status}</span><ApprovalSteps type="cash_advance" id={a.id} /></td>
              <td class="space-x-1">
                {#if a.status === 'pending'}
                  <button class="btn btn-primary" onclick={() => reviewAdvance(a.id, true)} disabled={busy}>Setujui</button>
                  <button class="btn btn-outline" onclick={() => reviewAdvance(a.id, false)} disabled={busy}>Tolak</button>
                {/if}
              </td>
            </tr>
          {:else}
            <tr><td colspan="7" class="text-center text-muted">Belum ada kasbon.</td></tr>
          {/each}
        </tbody>
      </table>
    </div>

  {:else if tab === 'bpjs'}
    <div class="card card-pad mt-4 grid gap-3 md:grid-cols-3">
      <p class="text-sm text-muted md:col-span-3">
        Iuran dihitung dari gaji pokok + tunjangan tetap untuk karyawan yang nomor BPJS-nya terisi di data karyawan.
        Kesehatan 1% karyawan + 4% perusahaan; JHT 2% + 3,7%; JP 1% + 2%; JKM 0,3%; JKK sesuai kelompok risiko.
        Batas upah JP disesuaikan BPJS setiap Maret, jadi perbarui di sini bila ada pengumuman baru.
        Upah di bawah UMK dihitung sebesar UMK. JP berhenti diiur setelah karyawan mencapai usia pensiun (dari tanggal lahir).
        JKP dibiayai pemerintah dan rekomposisi JKK/JKM, jadi tidak memotong gaji (ditandai di laporan BPJS).
      </p>
      <div>
        <label class="label" for="bpjs-jkk">Tarif JKK (%)</label>
        <select class="input" id="bpjs-jkk" bind:value={bpjs.jkk_rate} disabled={!canEdit}>
          {#each jkkRates as r (r)}<option value={r}>{r.toLocaleString('id-ID')}%</option>{/each}
        </select>
      </div>
      <div>
        <label class="label" for="bpjs-kes">Batas upah BPJS Kesehatan</label>
        <MoneyInput class="input" id="bpjs-kes" bind:value={bpjs.kes_wage_cap} disabled={!canEdit} />
      </div>
      <div>
        <label class="label" for="bpjs-jp">Batas upah Jaminan Pensiun</label>
        <MoneyInput class="input" id="bpjs-jp" bind:value={bpjs.jp_wage_cap} disabled={!canEdit} />
      </div>
      <div>
        <label class="label" for="bpjs-umk">UMK (dasar upah minimum, 0 = tidak diatur)</label>
        <MoneyInput class="input" id="bpjs-umk" bind:value={bpjs.min_wage} disabled={!canEdit} />
      </div>
      <div>
        <label class="label" for="bpjs-age">Usia pensiun JP (tahun)</label>
        <input class="input" id="bpjs-age" type="number" min="56" max="65" bind:value={bpjs.jp_max_age} disabled={!canEdit} />
      </div>
      {#if canEdit}
        <div class="md:col-span-3"><button class="btn btn-primary" onclick={saveBPJS} disabled={busy}>Simpan parameter BPJS</button></div>
      {/if}
    </div>

  {:else if tab === 'slip'}
    <PayslipLayoutCard {canEdit} />
  {:else if tab === 'honor'}
    <HonorariumCard {canCreate} {canEdit} {canApprove} />
  {/if}
{/if}
