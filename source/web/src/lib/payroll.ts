// Tipe, label, dan hitungan tampilan halaman /payroll.
export type Component = { id: string; code: string; name: string; type: 'earning' | 'deduction'; is_fixed: boolean; is_taxable: boolean; is_active: boolean };
export type Run = {
  id: string; period: string; run_type: 'monthly' | 'thr' | 'extra'; run_no: string; status: 'draft' | 'finalized' | 'cancelled';
  gross_total: number; deduction_total: number; pph_total: number; net_total: number; calculated_at: string | null; finalized_at: string | null;
  ias_status: string; ias_number: string | null; ias_error: string | null; item_count?: number;
  cancel_reason?: string; corrects_run_id: string | null; reversal_ias_status: string; reversal_ias_error: string | null;
};
export type Breakdown = { code: string; name: string; kind: string; amount: number; note?: string };
export type Item = {
  id: string; employee_id: string; employee_name: string; department_name: string; position_name: string; earnings_total: number; deductions_total: number;
  pph21: number; pph_dtp: number; tax_type: string; net_pay: number; ptkp_status: string; ter_category: string; ter_rate: number; slip_no: string | null; breakdown: Breakdown[];
};
export type RunDetail = { run: Run; items: Item[] };
export type Review = { issues: { code: string; names: string[] }[]; previous_period: string; previous: { employee_id: string | null; employee_name: string; net_pay: number }[] };

export const runTypes: Record<string, string> = { monthly: 'Gaji bulanan', thr: 'THR', extra: 'Slip tambahan' };
export const runStatuses: Record<string, [string, string]> = { draft: ['Draft', 'badge-warning'], finalized: ['Final', 'badge-success'], cancelled: ['Batal', 'badge-neutral'] };
export const iasLabels: Record<string, string> = { none: 'Belum dikirim', draft: 'Draf di IAS', posted: 'Terposting', reversed: 'Dibalik', failed: 'Gagal kirim' };

/** Hal yang diperiksa sebelum finalisasi. fix = halaman tempat memperbaikinya. */
export const issueText: Record<string, { title: string; help: string; fix?: string }> = {
  period_open: { title: 'Periode belum berakhir', help: 'Kehadiran setelah hari ini belum terhitung. Hitung ulang setelah akhir bulan sebelum finalisasi.' },
  no_salary: { title: 'Belum punya komponen gaji', help: 'Tidak ikut dihitung dan tidak mendapat slip.' },
  non_positive: { title: 'Gaji bersih nol atau minus', help: 'Potongan melebihi pendapatan. Periksa alpa, kasbon, atau denda.' },
  no_bank: { title: 'Rekening belum lengkap', help: 'Tidak bisa ditransfer lewat berkas bank.', fix: '/employees' },
  no_ptkp: { title: 'Status PTKP kosong', help: 'PPh 21 dihitung sebagai TK/0.', fix: '/employees' },
  pending_overtime: { title: 'Lembur menunggu persetujuan', help: 'Belum masuk hitungan sampai disetujui.', fix: '/approvals' },
  pending_reimbursement: { title: 'Reimbursement menunggu persetujuan', help: 'Belum masuk hitungan sampai disetujui.', fix: '/approvals' },
  pending_leave: { title: 'Cuti menunggu persetujuan', help: 'Hari itu masih bisa terhitung alpa.', fix: '/approvals' },
  pending_correction: { title: 'Koreksi presensi menunggu persetujuan', help: 'Hari itu masih bisa terhitung alpa atau telat.', fix: '/approvals' }
};

export const rp = (n: number | null | undefined) => (n && n < 0 ? '-' : '') + 'Rp ' + Math.abs(n ?? 0).toLocaleString('id-ID');
/** Rp 128,4 jt untuk kartu ringkas dan label grafik. */
export const rpShort = (n: number) => 'Rp ' + n.toLocaleString('id-ID', { notation: 'compact', maximumFractionDigits: 1 });
export const periodLabel = (p: string, month: 'long' | 'short' = 'long') => new Date(`${p}-01T00:00:00Z`).toLocaleDateString('id-ID', { month, year: 'numeric', timeZone: 'UTC' });

/** Slip dua kolom. Iuran perusahaan dan pajak DTP hanya informasi: tidak mengubah gaji bersih. */
export function slip(it: Item) {
  const info = it.breakdown.filter((b) => b.kind === 'bpjs_company' || b.kind === 'tax_dtp');
  const earnings = it.breakdown.filter((b) => ['earning', 'overtime', 'reimbursement'].includes(b.kind));
  const deductions = it.breakdown.filter((b) => !info.includes(b) && !earnings.includes(b));
  return { earnings, deductions, info, tax: it.pph21 - it.pph_dtp };
}

/** Langkah run: 0 belum dihitung, 1 siap diperiksa, 2 final. */
export const runStep = (r: Run) => (r.status === 'finalized' ? 2 : r.calculated_at ? 1 : 0);

/** Enam payroll bulanan final terakhir, urut waktu. */
export const trend = (runs: Run[]) => runs.filter((r) => r.run_type === 'monthly' && r.status === 'finalized').sort((a, b) => a.period.localeCompare(b.period)).slice(-6);

/** Hasil penyesuaian massal untuk satu nominal; sama dengan payroll.AdjustSalaries di server. */
export const adjusted = (amount: number, mode: string, value: number) => (mode === 'set' ? value : Math.max(0, mode === 'percent' ? Math.round((amount * (100 + value)) / 100) : amount + value));
