<script lang="ts">
  import { onMount } from 'svelte';
  import { ApiError, api } from '#lib/api';
  import MoneyInput from '#lib/MoneyInput.svelte';
  import { auth } from '#lib/auth.svelte';
  import ApprovalSteps from '#lib/ApprovalSteps.svelte';
  import Icon from '#lib/Icon.svelte';
  import { API_BASE, getAccessToken } from '#lib/tokens';

  type Employee = { id: string; name: string; employee_no: string };
  type SummaryRow = { period: string; run_type: string; run_no: string; ias_status: string; items: number; gross: number; deduction: number; pph: number; pph26: number; net: number };
  type DeptRow = { department: string; employees: number; gross: number; pph: number; pph26: number; net: number };
  type PPhRow = { employee_id: string; employee_name: string; npwp?: string; ptkp_status: string; gross: number; pph: number; net: number; tax_type: string; pph_dtp: number; withholder_name: string; withholder_npwp: string };
  type WithholderRow = { withholder_name: string; withholder_npwp: string; tax_type: string; employees: number; gross: number; pph: number; pph_dtp: number; net: number };
  type OvertimeRow = { employee_name: string; requests: number; hours: number; amount: number };
  type CostRow = { period: string; items: number; gross: number; pph: number; pph26: number; net: number; bpjs_company: number };
  type BPJSRow = { period: string; employee_name: string; wage: number; kes_employee: number; kes_company: number; jht_employee: number; jht_company: number; jkk: number; jkm: number; jp_employee: number; jp_company: number; kes_family: number; total_employee: number; total_company: number; jkp_eligible: boolean };
  type A1Row = { employee_id: string; employee_name: string; npwp?: string; ptkp_status: string; number: string; months: number; gross: number; biaya_jabatan: number; net: number; pkp: number; pph_terutang: number; pph_withheld: number; net_pay: number };
  type Reimb = { id: string; employee_id: string; employee_name: string; category: string; expense_date: string; amount: number; note?: string; status: string; review_note?: string; attachment_count?: number };
  type ReimbReportRow = { employee_name: string; requests: number; pending: number; approved: number; rejected: number; paid: number; total_approved: number; total_paid: number; total_unpaid: number };

  function localDate(d = new Date()): string {
    const m = String(d.getMonth() + 1).padStart(2, '0');
    const day = String(d.getDate()).padStart(2, '0');
    return `${d.getFullYear()}-${m}-${day}`;
  }

  let year = $state(String(new Date().getFullYear()));
  let loading = $state(true);
  let busy = $state(false);
  let error = $state('');
  let message = $state('');

  let summary = $state<SummaryRow[]>([]);
  let departments = $state<DeptRow[]>([]);
  let pph = $state<PPhRow[]>([]);
  let byWithholder = $state<WithholderRow[]>([]);
  let reimbReport = $state<ReimbReportRow[]>([]);
  let overtime = $state<OvertimeRow[]>([]);
  let cost = $state<CostRow[]>([]);
  let bpjs = $state<BPJSRow[]>([]);
  let a1 = $state<A1Row[]>([]);
  let reimbs = $state<Reimb[]>([]);
  // Foto nota per reimbursement, dimuat saat tombol "Nota" diklik.
  let notes = $state<Record<string, string[]>>({});
  async function toggleNotes(id: string) {
    if (notes[id]) {
      delete notes[id];
      return;
    }
    try {
      notes[id] = (await api<{ items: string[] }>(`/api/v1/reimbursements/${id}/attachments`)).items;
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Gagal memuat foto nota.';
    }
  }
  let employees = $state<Employee[]>([]);

  let reimbForm = $state({ employee_id: '', category: '', expense_date: localDate(), amount: 0, note: '' });

  const canView = $derived(auth.can('reports', 'view'));
  const canIssueA1 = $derived(auth.can('reports', 'approve'));
  // Kartu reimbursement di halaman ini memakai izin reimbursements, terpisah dari laporan.
  const canReimbView = $derived(auth.can('reimbursements', 'view'));
  const canCreate = $derived(auth.can('reimbursements', 'create'));
  const canApprove = $derived(auth.can('reimbursements', 'approve'));
  const hasUnissuedA1 = $derived(a1.some((a) => !a.number));

  function rp(n: number | null | undefined): string {
    return 'Rp ' + (n ?? 0).toLocaleString('id-ID');
  }

  function a1Diff(a: A1Row): number {
    return a.pph_terutang - a.pph_withheld;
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
      const q = `year=${encodeURIComponent(year)}`;
      const none = { items: [] };
      const rep = <T,>(path: string): Promise<{ items: T[] }> => (canView ? api<{ items: T[] }>(path) : Promise.resolve(none));
      const [s, d, p, o, c, a, r, e, b, w, rr] = await Promise.all([
        rep<SummaryRow>(`/api/v1/payroll-reports/summary?${q}`),
        rep<DeptRow>(`/api/v1/payroll-reports/departments?${q}`),
        rep<PPhRow>(`/api/v1/payroll-reports/pph21?${q}`),
        rep<OvertimeRow>(`/api/v1/payroll-reports/overtime?${q}`),
        rep<CostRow>(`/api/v1/payroll-reports/cost?${q}`),
        rep<A1Row>(`/api/v1/payroll-a1?${q}`),
        canReimbView ? api<{ items: Reimb[] }>('/api/v1/reimbursements') : Promise.resolve({ items: [] as Reimb[] }),
        api<{ items: Employee[] }>('/api/v1/employees?status=active&limit=200').catch(() => ({ items: [] as Employee[] })),
        rep<BPJSRow>(`/api/v1/payroll-reports/bpjs?${q}`),
        rep<WithholderRow>(`/api/v1/payroll-reports/pph21-withholders?${q}`),
        rep<ReimbReportRow>(`/api/v1/payroll-reports/reimbursements?${q}`)
      ]);
      summary = s.items;
      departments = d.items;
      pph = p.items;
      overtime = o.items;
      cost = c.items;
      a1 = a.items;
      reimbs = r.items;
      employees = e.items;
      bpjs = b.items;
      byWithholder = w.items;
      reimbReport = rr.items;
      if (!reimbForm.employee_id && employees.length > 0) reimbForm.employee_id = employees[0].id;
    } catch (err) {
      error = fail(err, 'Gagal memuat laporan payroll.');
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

  async function download(path: string, filename: string) {
    error = '';
    try {
      const res = await fetch(`${API_BASE}${path}`, { headers: { Authorization: `Bearer ${getAccessToken() ?? ''}` } });
      if (!res.ok) throw new Error('Gagal mengunduh berkas.');
      const blob = await res.blob();
      const url = URL.createObjectURL(blob);
      const el = document.createElement('a');
      el.href = url;
      el.download = filename;
      el.click();
      URL.revokeObjectURL(url);
    } catch (err) {
      error = err instanceof Error ? err.message : 'Gagal mengunduh berkas.';
    }
  }

  function createReimb() {
    return act(async () => {
      await api('/api/v1/reimbursements', {
        method: 'POST',
        body: JSON.stringify({ ...reimbForm, amount: Number(reimbForm.amount), employee_id: reimbForm.employee_id || undefined })
      });
      reimbForm = { ...reimbForm, category: '', amount: 0, note: '' };
      await load();
    }, 'Pengajuan reimbursement dicatat. Setelah disetujui, masuk payroll bulan berikutnya sesuai tanggal pengeluaran.');
  }

  function reviewReimb(id: string, approve: boolean) {
    return act(async () => {
      const res = await api<{ status: string }>(`/api/v1/reimbursements/${id}/${approve ? 'approve' : 'reject'}`, { method: 'POST' });
      await load();
      message = res.status === 'pending' ? 'Tahap disetujui; menunggu persetujuan tahap berikutnya.' : approve ? 'Reimbursement disetujui.' : 'Reimbursement ditolak.';
    });
  }

  function issueA1() {
    return act(async () => {
      await api('/api/v1/payroll-a1/issue', { method: 'POST', body: JSON.stringify({ year }) });
      await load();
    }, 'Nomor bukti potong 1721-A1 diterbitkan.');
  }

  onMount(() => {
    if (canView || canReimbView) load();
    else loading = false;
  });
</script>

<div class="flex flex-wrap items-end justify-between gap-4">
  <div>
    <p class="text-xs font-semibold text-muted">Payroll / Laporan</p>
    <h1 class="mt-1 text-2xl font-extrabold tracking-tight">Laporan Payroll & 1721-A1</h1>
    <p class="mt-1 text-sm text-muted">Ringkasan gaji, per departemen, PPh 21, lembur, kasbon, biaya tenaga kerja, bukti potong tahunan, dan reimbursement.</p>
  </div>
  <div class="flex items-end gap-2">
    <div><label class="label" for="rp-year">Tahun pajak</label><input class="input" id="rp-year" bind:value={year} style="width: 100px" /></div>
    <button class="btn btn-outline" onclick={() => load()} disabled={busy || !(canView || canReimbView)}><Icon name="refresh" /> Muat</button>
  </div>
</div>

{#if loading}
  <p class="mt-6 text-sm text-muted">Memuat…</p>
{:else if !canView && !canReimbView}
  <p class="mt-6 text-sm text-muted">Peran Anda tidak memiliki izin melihat laporan payroll atau reimbursement.</p>
{:else}
  {#if message}<p class="mt-4 text-sm text-success">{message}</p>{/if}
  {#if error}<p class="mt-4 rounded-xl border border-danger/40 bg-danger-soft px-4 py-3 text-sm text-danger">{error}</p>{/if}
  {#if canView}

  <div class="card mt-5">
    <div class="card-head">
      <p class="card-title">Ringkasan gaji ({year})</p>
      <span class="flex gap-1"><button class="btn btn-ghost" onclick={() => download(`/api/v1/payroll-reports/summary?year=${year}&format=csv`, `laporan-ringkasan-gaji-${year}.csv`)}>Unduh CSV</button><button class="btn btn-ghost" onclick={() => download(`/api/v1/payroll-reports/summary?year=${year}&format=xlsx`, `laporan-ringkasan-gaji-${year}.xlsx`)}>Unduh Excel</button><button class="btn btn-ghost" onclick={() => download(`/api/v1/payroll-reports/summary?year=${year}&format=pdf`, `laporan-ringkasan-gaji-${year}.pdf`)}>Unduh PDF</button></span>
    </div>
    <div class="table-wrap">
      <table class="table">
        <thead><tr><th>Periode</th><th>Jenis</th><th>Karyawan</th><th>Bruto</th><th>Potongan</th><th>PPh 21</th><th>Bersih</th><th>IAS</th></tr></thead>
        <tbody>
          {#each summary as r (`${r.period}-${r.run_type}-${r.run_no}`)}
            <tr><td class="font-mono text-xs">{r.period}</td><td>{r.run_type === 'thr' ? 'THR' : 'Bulanan'}</td><td>{r.items}</td><td>{rp(r.gross)}</td><td>{rp(r.deduction)}</td><td>{rp(r.pph)}{#if r.pph26}<span class="block text-xs text-muted">PPh 26 {rp(r.pph26)}</span>{/if}</td><td class="font-semibold">{rp(r.net)}</td><td>{r.ias_status}</td></tr>
          {:else}
            <tr><td colspan="8" class="text-center text-muted">Belum ada payroll final di tahun ini.</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
  </div>

  <div class="mt-4 grid gap-4 lg:grid-cols-2">
    <div class="card">
      <div class="card-head"><p class="card-title">Biaya tenaga kerja per bulan</p><span class="flex gap-1"><button class="btn btn-ghost" onclick={() => download(`/api/v1/payroll-reports/cost?year=${year}&format=csv`, `biaya-tenaga-kerja-${year}.csv`)}>CSV</button><button class="btn btn-ghost" onclick={() => download(`/api/v1/payroll-reports/cost?year=${year}&format=xlsx`, `biaya-tenaga-kerja-${year}.xlsx`)}>Excel</button><button class="btn btn-ghost" onclick={() => download(`/api/v1/payroll-reports/cost?year=${year}&format=pdf`, `biaya-tenaga-kerja-${year}.pdf`)}>PDF</button></span></div>
      <div class="table-wrap">
        <table class="table">
          <thead><tr><th>Periode</th><th>Karyawan</th><th>Bruto</th><th>PPh 21</th><th>Bersih</th><th>BPJS perusahaan</th></tr></thead>
          <tbody>
            {#each cost as c (c.period)}
              <tr><td class="font-mono text-xs">{c.period}</td><td>{c.items}</td><td>{rp(c.gross)}</td><td>{rp(c.pph)}{#if c.pph26}<span class="block text-xs text-muted">PPh 26 {rp(c.pph26)}</span>{/if}</td><td>{rp(c.net)}</td><td>{rp(c.bpjs_company)}</td></tr>
            {:else}
              <tr><td colspan="6" class="text-center text-muted">Belum ada data.</td></tr>
            {/each}
          </tbody>
        </table>
      </div>
    </div>

    <div class="card">
      <div class="card-head"><p class="card-title">Per departemen</p><span class="flex gap-1"><button class="btn btn-ghost" onclick={() => download(`/api/v1/payroll-reports/departments?year=${year}&format=csv`, `laporan-per-departemen-${year}.csv`)}>CSV</button><button class="btn btn-ghost" onclick={() => download(`/api/v1/payroll-reports/departments?year=${year}&format=xlsx`, `laporan-per-departemen-${year}.xlsx`)}>Excel</button><button class="btn btn-ghost" onclick={() => download(`/api/v1/payroll-reports/departments?year=${year}&format=pdf`, `laporan-per-departemen-${year}.pdf`)}>PDF</button></span></div>
      <div class="table-wrap">
        <table class="table">
          <thead><tr><th>Departemen</th><th>Karyawan</th><th>Bruto</th><th>PPh 21</th><th>Bersih</th></tr></thead>
          <tbody>
            {#each departments as d (d.department)}
              <tr><td>{d.department}</td><td>{d.employees}</td><td>{rp(d.gross)}</td><td>{rp(d.pph)}{#if d.pph26}<span class="block text-xs text-muted">PPh 26 {rp(d.pph26)}</span>{/if}</td><td>{rp(d.net)}</td></tr>
            {:else}
              <tr><td colspan="5" class="text-center text-muted">Belum ada data.</td></tr>
            {/each}
          </tbody>
        </table>
      </div>
    </div>

    <div class="card">
      <div class="card-head"><p class="card-title">Rekap PPh 21 per karyawan</p><span class="flex gap-1"><button class="btn btn-ghost" onclick={() => download(`/api/v1/payroll-reports/pph21?year=${year}&format=csv`, `rekap-pph21-${year}.csv`)}>CSV</button><button class="btn btn-ghost" onclick={() => download(`/api/v1/payroll-reports/pph21?year=${year}&format=xlsx`, `rekap-pph21-${year}.xlsx`)}>Excel</button><button class="btn btn-ghost" onclick={() => download(`/api/v1/payroll-reports/pph21?year=${year}&format=pdf`, `rekap-pph21-${year}.pdf`)}>PDF</button></span></div>
      <div class="table-wrap">
        <table class="table">
          <thead><tr><th>Karyawan</th><th>NPWP</th><th>PTKP</th><th>Pemotong</th><th>Bruto</th><th>PPh</th><th>DTP</th></tr></thead>
          <tbody>
            {#each pph as p (p.employee_id + p.tax_type)}
              <tr>
                <td>{p.employee_name}{#if p.tax_type === 'pph26'} <span class="badge badge-info">PPh 26</span>{/if}</td>
                <td class="font-mono text-xs">{p.npwp || '—'}</td><td>{p.ptkp_status}</td>
                <td class="text-xs">{p.withholder_name || '—'}{#if p.withholder_npwp}<span class="block font-mono text-muted">{p.withholder_npwp}</span>{/if}</td>
                <td>{rp(p.gross)}</td><td>{rp(p.pph)}</td><td>{p.pph_dtp ? rp(p.pph_dtp) : '—'}</td>
              </tr>
            {:else}
              <tr><td colspan="7" class="text-center text-muted">Belum ada data.</td></tr>
            {/each}
          </tbody>
        </table>
      </div>
    </div>

    <div class="card">
      <div class="card-head"><p class="card-title">Rekap PPh 21 per pemotong</p><span class="flex gap-1"><button class="btn btn-ghost" onclick={() => download(`/api/v1/payroll-reports/pph21-withholders?year=${year}&format=csv`, `rekap-pph21-per-pemotong-${year}.csv`)}>CSV</button><button class="btn btn-ghost" onclick={() => download(`/api/v1/payroll-reports/pph21-withholders?year=${year}&format=xlsx`, `rekap-pph21-per-pemotong-${year}.xlsx`)}>Excel</button><button class="btn btn-ghost" onclick={() => download(`/api/v1/payroll-reports/pph21-withholders?year=${year}&format=pdf`, `rekap-pph21-per-pemotong-${year}.pdf`)}>PDF</button></span></div>
      <div class="table-wrap">
        <table class="table">
          <thead><tr><th>Pemotong</th><th>NPWP</th><th>Jenis</th><th>Karyawan</th><th>Bruto</th><th>PPh</th><th>DTP</th><th>Bersih</th></tr></thead>
          <tbody>
            {#each byWithholder as w (`${w.withholder_npwp}-${w.withholder_name}-${w.tax_type}`)}
              <tr>
                <td>{w.withholder_name || '—'}</td><td class="font-mono text-xs">{w.withholder_npwp || '—'}</td>
                <td>{w.tax_type === 'pph26' ? 'PPh 26' : 'PPh 21'}</td><td>{w.employees}</td>
                <td>{rp(w.gross)}</td><td>{rp(w.pph)}</td><td>{w.pph_dtp ? rp(w.pph_dtp) : '—'}</td><td>{rp(w.net)}</td>
              </tr>
            {:else}
              <tr><td colspan="8" class="text-center text-muted">Belum ada data.</td></tr>
            {/each}
          </tbody>
        </table>
      </div>
    </div>

    <div class="card">
      <div class="card-head"><p class="card-title">Rekap lembur</p><span class="flex gap-1"><button class="btn btn-ghost" onclick={() => download(`/api/v1/payroll-reports/overtime?year=${year}&format=csv`, `rekap-lembur-${year}.csv`)}>CSV</button><button class="btn btn-ghost" onclick={() => download(`/api/v1/payroll-reports/overtime?year=${year}&format=xlsx`, `rekap-lembur-${year}.xlsx`)}>Excel</button><button class="btn btn-ghost" onclick={() => download(`/api/v1/payroll-reports/overtime?year=${year}&format=pdf`, `rekap-lembur-${year}.pdf`)}>PDF</button></span></div>
      <div class="table-wrap">
        <table class="table">
          <thead><tr><th>Karyawan</th><th>Pengajuan</th><th>Jam</th><th>Upah</th></tr></thead>
          <tbody>
            {#each overtime as o (o.employee_name)}
              <tr><td>{o.employee_name}</td><td>{o.requests}</td><td>{o.hours}</td><td>{rp(o.amount)}</td></tr>
            {:else}
              <tr><td colspan="4" class="text-center text-muted">Belum ada lembur disetujui.</td></tr>
            {/each}
          </tbody>
        </table>
      </div>
    </div>
  </div>

  <div class="card mt-4">
    <div class="card-head"><p class="card-title">Rekap iuran BPJS ({year})</p><span class="flex gap-1"><button class="btn btn-ghost" onclick={() => download(`/api/v1/payroll-reports/bpjs?year=${year}&format=csv`, `rekap-bpjs-${year}.csv`)}>CSV</button><button class="btn btn-ghost" onclick={() => download(`/api/v1/payroll-reports/bpjs?year=${year}&format=xlsx`, `rekap-bpjs-${year}.xlsx`)}>Excel</button><button class="btn btn-ghost" onclick={() => download(`/api/v1/payroll-reports/bpjs?year=${year}&format=pdf`, `rekap-bpjs-${year}.pdf`)}>PDF</button></span></div>
    <div class="table-wrap">
      <table class="table">
        <thead><tr><th>Periode</th><th>Karyawan</th><th>Upah</th><th>Kes (K/P)</th><th>JHT (K/P)</th><th>JKK</th><th>JKM</th><th>JP (K/P)</th><th>Total karyawan</th><th>Total perusahaan</th><th title="Jaminan Kehilangan Pekerjaan: iuran dibayar pemerintah + rekomposisi JKK/JKM, tidak memotong gaji">JKP</th></tr></thead>
        <tbody>
          {#each bpjs as b, i (i)}
            <tr>
              <td class="font-mono text-xs">{b.period}</td><td>{b.employee_name}</td><td>{rp(b.wage)}</td>
              <td>{rp(b.kes_employee)} / {rp(b.kes_company)}{#if b.kes_family > 0}<span class="block text-xs text-muted">+ keluarga {rp(b.kes_family)}</span>{/if}</td><td>{rp(b.jht_employee)} / {rp(b.jht_company)}</td>
              <td>{rp(b.jkk)}</td><td>{rp(b.jkm)}</td><td>{rp(b.jp_employee)} / {rp(b.jp_company)}</td>
              <td>{rp(b.total_employee)}</td><td class="font-semibold">{rp(b.total_company)}</td><td>{b.jkp_eligible ? 'Peserta' : '-'}</td>
            </tr>
          {:else}
            <tr><td colspan="11" class="text-center text-muted">Belum ada iuran BPJS di payroll final. Isi nomor BPJS karyawan agar iuran dihitung.</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
  </div>

  <div class="card mt-4">
    <div class="card-head">
      <p class="card-title">Bukti potong 1721-A1 ({year})</p>
      <div class="flex flex-wrap items-center gap-2">
        {#if canIssueA1 && hasUnissuedA1}
          <button class="btn btn-outline" onclick={issueA1} disabled={busy}>Terbitkan nomor A1</button>
        {:else if a1.length > 0 && !hasUnissuedA1}
          <span class="text-xs text-muted">Semua nomor A1 sudah diterbitkan</span>
        {/if}
        <button class="btn btn-ghost" onclick={() => download(`/api/v1/payroll-a1/csv?year=${year}`, `1721-A1-${year}.csv`)} disabled={busy}>Unduh CSV</button>
        <button class="btn btn-ghost" onclick={() => download(`/api/v1/payroll-a1/csv?year=${year}&format=xlsx`, `1721-A1-${year}.xlsx`)} disabled={busy}>Unduh Excel</button>
      </div>
    </div>
    <div class="table-wrap">
      <table class="table">
        <thead><tr><th>Nomor</th><th>Karyawan</th><th>NPWP</th><th>PTKP</th><th>Bulan</th><th>Bruto</th><th>Biaya Jabatan</th><th>PKP</th><th>PPh Terutang</th><th>PPh Dipotong</th><th>Selisih</th><th>Aksi</th></tr></thead>
        <tbody>
          {#each a1 as a (a.employee_id)}
            <tr>
              <td class="font-mono text-xs">{#if a.number}{a.number}{:else}<span class="badge badge-neutral">Belum terbit</span>{/if}</td>
              <td>{a.employee_name}</td>
              <td class="font-mono text-xs">{a.npwp || '—'}</td>
              <td>{a.ptkp_status}</td>
              <td>{a.months}</td>
              <td>{rp(a.gross)}</td>
              <td>{rp(a.biaya_jabatan)}</td>
              <td>{rp(a.pkp)}</td>
              <td>{rp(a.pph_terutang)}</td>
              <td>{rp(a.pph_withheld)}</td>
              <td class={a1Diff(a) === 0 ? '' : a1Diff(a) > 0 ? 'text-danger' : 'text-warning'}>
                {rp(a1Diff(a))} <span class="text-xs text-muted">{a1Diff(a) > 0 ? 'kurang potong' : a1Diff(a) < 0 ? 'lebih potong' : 'pas'}</span>
              </td>
              <td>
                {#if a.number}
                  <button class="btn btn-ghost" onclick={() => download(`/api/v1/payroll-a1/pdf?year=${year}&employee_id=${a.employee_id}`, `1721-A1-${year}-${a.employee_name}.pdf`)}>PDF</button>
                {:else}
                  <span class="text-xs text-muted">Terbitkan dulu</span>
                {/if}
              </td>
            </tr>
          {:else}
            <tr><td colspan="12" class="text-center text-muted">Belum ada data payroll final untuk tahun ini.</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
  </div>

  <div class="card mt-4">
    <div class="card-head"><p class="card-title">Rekap reimbursement ({year})</p><span class="flex gap-1"><button class="btn btn-ghost" onclick={() => download(`/api/v1/payroll-reports/reimbursements?year=${year}&format=csv`, `rekap-reimbursement-${year}.csv`)}>CSV</button><button class="btn btn-ghost" onclick={() => download(`/api/v1/payroll-reports/reimbursements?year=${year}&format=xlsx`, `rekap-reimbursement-${year}.xlsx`)}>Excel</button><button class="btn btn-ghost" onclick={() => download(`/api/v1/payroll-reports/reimbursements?year=${year}&format=pdf`, `rekap-reimbursement-${year}.pdf`)}>PDF</button></span></div>
    <div class="table-wrap">
      <table class="table">
        <thead><tr><th>Karyawan</th><th>Pengajuan</th><th>Menunggu</th><th>Disetujui</th><th>Ditolak</th><th>Total disetujui</th><th>Dibayar</th><th>Belum dibayar</th></tr></thead>
        <tbody>
          {#each reimbReport as rr (rr.employee_name)}
            <tr><td>{rr.employee_name}</td><td>{rr.requests}</td><td>{rr.pending}</td><td>{rr.approved}</td><td>{rr.rejected}</td><td>{rp(rr.total_approved)}</td><td>{rp(rr.total_paid)}</td><td class={rr.total_unpaid > 0 ? 'text-warning' : ''}>{rp(rr.total_unpaid)}</td></tr>
          {:else}
            <tr><td colspan="8" class="text-center text-muted">Belum ada reimbursement di tahun ini.</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
  </div>

  {/if}

  {#if canReimbView}
  <div class="card mt-4">
    <div class="card-head"><p class="card-title">Reimbursement</p></div>
    {#if canCreate}
      <form class="card-pad grid gap-3 border-b border-line md:grid-cols-6" onsubmit={(e) => { e.preventDefault(); createReimb(); }}>
        <div class="md:col-span-2">
          <label class="label" for="rb-emp">Karyawan</label>
          <select class="input" id="rb-emp" bind:value={reimbForm.employee_id} required>
            {#each employees as e (e.id)}<option value={e.id}>{e.name}</option>{/each}
          </select>
        </div>
        <div><label class="label" for="rb-cat">Kategori</label><input class="input" id="rb-cat" bind:value={reimbForm.category} placeholder="Transport" required /></div>
        <div><label class="label" for="rb-date">Tanggal</label><input class="input" id="rb-date" type="date" bind:value={reimbForm.expense_date} required /></div>
        <div><label class="label" for="rb-amt">Nominal (Rp)</label><MoneyInput class="input" id="rb-amt" bind:value={reimbForm.amount} required /></div>
        <div><label class="label" for="rb-note">Catatan</label><input class="input" id="rb-note" bind:value={reimbForm.note} /></div>
        <div class="md:col-span-6"><button class="btn btn-primary" disabled={busy}><Icon name="plus" /> Catat reimbursement</button></div>
      </form>
    {/if}
    <div class="table-wrap">
      <table class="table">
        <thead><tr><th>Karyawan</th><th>Kategori</th><th>Tanggal</th><th>Nominal</th><th>Status</th><th>Catatan</th><th>Aksi</th></tr></thead>
        <tbody>
          {#each reimbs as r (r.id)}
            <tr>
              <td>{r.employee_name}</td>
              <td>
                {r.category}
                {#if r.attachment_count}
                  <button class="btn btn-outline ml-1 px-2 py-0.5 text-xs" onclick={() => toggleNotes(r.id)}>Nota ({r.attachment_count})</button>
                  {#if notes[r.id]}
                    <div class="mt-2 flex flex-wrap gap-2">
                      {#each notes[r.id] as src, i (i)}
                        <a href={src} download="nota-{r.id}-{i + 1}.jpg" title="Unduh nota {i + 1}"><img {src} alt="Nota {i + 1}" class="h-40 rounded border border-line object-contain" /></a>
                      {/each}
                    </div>
                  {/if}
                {/if}
              </td>
              <td>{r.expense_date}</td>
              <td>{rp(r.amount)}</td>
              <td><span class="badge {r.status === 'approved' ? 'badge-success' : r.status === 'rejected' ? 'badge-danger' : 'badge-neutral'}">{r.status}</span><ApprovalSteps type="reimbursement" id={r.id} /></td>
              <td class="text-xs text-muted">{r.note || '—'}{r.review_note ? ` · ${r.review_note}` : ''}</td>
              <td class="space-x-1">
                {#if r.status === 'pending' && canApprove}
                  <button class="btn btn-primary" onclick={() => reviewReimb(r.id, true)} disabled={busy}>Setujui</button>
                  <button class="btn btn-outline" onclick={() => reviewReimb(r.id, false)} disabled={busy}>Tolak</button>
                {:else}
                  <span class="text-xs text-muted">—</span>
                {/if}
              </td>
            </tr>
          {:else}
            <tr><td colspan="7" class="text-center text-muted">Belum ada reimbursement.</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
  </div>
  {/if}
{/if}
