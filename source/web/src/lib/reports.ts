// Definisi laporan di /reports: satu daftar kolom per laporan, ditampilkan oleh ReportTable.svelte.
import { iasLabels, periodLabel, runTypes } from '#lib/payroll';

export type Row = Record<string, string | number | boolean | undefined>;
export type Column = {
  key: string;
  label: string;
  /** money = rupiah dan dijumlahkan di baris total; num = angka biasa. */
  type?: 'money' | 'num';
  /** Angka biasa yang ikut dijumlahkan. */
  sum?: boolean;
  /** Disembunyikan bila semua barisnya kosong atau nol. */
  optional?: boolean;
  /** Hanya tampil bila IAS dipakai. */
  ias?: boolean;
  text?: (r: Row) => string;
  /** Keterangan kecil di bawah isi sel. */
  sub?: (r: Row) => string;
};
export type Report = { id: string; label: string; file: string; empty: string; note?: string; months?: boolean; columns: Column[] };

const period: Column = { key: 'period', label: 'Periode', text: (r) => periodLabel(String(r.period)) };
const taxes: Column[] = [{ key: 'pph', label: 'PPh 21', type: 'money' }, { key: 'pph26', label: 'PPh 26', type: 'money', optional: true }];
const taxType: Column = { key: 'tax_type', label: 'Jenis', text: (r) => (r.tax_type === 'pph26' ? 'PPh 26' : 'PPh 21') };
const dtp: Column = { key: 'pph_dtp', label: 'Ditanggung pemerintah', type: 'money', optional: true };
const advanceStatus: Record<string, string> = { pending: 'Menunggu', active: 'Berjalan', paid: 'Lunas', rejected: 'Ditolak', cancelled: 'Dibatalkan' };

export const reports: Record<string, Report> = {
  cost: {
    id: 'cost', label: 'Per bulan', file: 'biaya-tenaga-kerja', empty: 'Belum ada payroll final di tahun ini.',
    columns: [period, { key: 'items', label: 'Slip', type: 'num', sum: true }, { key: 'gross', label: 'Bruto', type: 'money' }, ...taxes, { key: 'net', label: 'Bersih', type: 'money' }, { key: 'bpjs_company', label: 'BPJS perusahaan', type: 'money' }]
  },
  summary: {
    id: 'summary', label: 'Per proses gaji', file: 'laporan-ringkasan-gaji', empty: 'Belum ada payroll final di tahun ini.',
    columns: [{ ...period, sub: (r) => `${runTypes[String(r.run_type)] ?? r.run_type}, ${r.run_no}` }, { key: 'items', label: 'Slip', type: 'num', sum: true }, { key: 'gross', label: 'Bruto', type: 'money' },
      { key: 'deduction', label: 'Potongan', type: 'money' }, ...taxes, { key: 'net', label: 'Bersih', type: 'money' }, { key: 'ias_status', label: 'Jurnal IAS', ias: true, text: (r) => iasLabels[String(r.ias_status)] ?? String(r.ias_status) }]
  },
  departments: {
    id: 'departments', label: 'Per departemen', file: 'laporan-per-departemen', empty: 'Belum ada payroll final di tahun ini.',
    columns: [{ key: 'department', label: 'Departemen' }, { key: 'employees', label: 'Karyawan', type: 'num' }, { key: 'gross', label: 'Bruto', type: 'money' }, ...taxes, { key: 'net', label: 'Bersih', type: 'money' }]
  },
  pph21: {
    id: 'pph21', label: 'Per karyawan', file: 'rekap-pph21', empty: 'Belum ada PPh dari payroll final di tahun ini.',
    columns: [{ key: 'employee_name', label: 'Karyawan', sub: (r) => (r.npwp ? `NPWP ${r.npwp}` : 'NPWP belum diisi') }, taxType, { key: 'ptkp_status', label: 'PTKP' },
      { key: 'withholder_name', label: 'Pemotong', sub: (r) => String(r.withholder_npwp ?? '') }, { key: 'gross', label: 'Bruto kena pajak', type: 'money' }, { key: 'pph', label: 'PPh', type: 'money' }, dtp]
  },
  'pph21-withholders': {
    id: 'pph21-withholders', label: 'Per pemotong', file: 'rekap-pph21-per-pemotong', empty: 'Belum ada PPh dari payroll final di tahun ini.',
    columns: [{ key: 'withholder_name', label: 'Pemotong', sub: (r) => (r.withholder_npwp ? `NPWP ${r.withholder_npwp}` : 'NPWP belum diisi') }, taxType, { key: 'employees', label: 'Karyawan', type: 'num' },
      { key: 'gross', label: 'Bruto kena pajak', type: 'money' }, { key: 'pph', label: 'PPh', type: 'money' }, dtp, { key: 'net', label: 'Bersih', type: 'money' }]
  },
  bpjs: {
    id: 'bpjs', label: 'Iuran BPJS', file: 'rekap-bpjs', months: true, empty: 'Belum ada iuran BPJS. Iuran dihitung bila nomor BPJS karyawan terisi.',
    note: 'K = dipotong dari karyawan, P = dibayar perusahaan. JKP tidak memotong gaji.',
    columns: [{ key: 'employee_name', label: 'Karyawan', sub: (r) => `${periodLabel(String(r.period))}${r.jkp_eligible ? ', peserta JKP' : ''}` }, { key: 'wage', label: 'Upah', type: 'money' },
      { key: 'kes_employee', label: 'Kes K', type: 'money' }, { key: 'kes_family', label: 'Kes keluarga', type: 'money', optional: true }, { key: 'kes_company', label: 'Kes P', type: 'money' },
      { key: 'jht_employee', label: 'JHT K', type: 'money' }, { key: 'jht_company', label: 'JHT P', type: 'money' }, { key: 'jp_employee', label: 'JP K', type: 'money' }, { key: 'jp_company', label: 'JP P', type: 'money' },
      { key: 'jkk', label: 'JKK P', type: 'money' }, { key: 'jkm', label: 'JKM P', type: 'money' }, { key: 'total_employee', label: 'Total K', type: 'money' }, { key: 'total_company', label: 'Total P', type: 'money' }]
  },
  overtime: {
    id: 'overtime', label: 'Lembur', file: 'rekap-lembur', empty: 'Belum ada lembur yang disetujui di tahun ini.',
    columns: [{ key: 'employee_name', label: 'Karyawan' }, { key: 'requests', label: 'Pengajuan', type: 'num', sum: true }, { key: 'hours', label: 'Jam', type: 'num', sum: true }, { key: 'amount', label: 'Upah lembur', type: 'money' }]
  },
  'cash-advances': {
    id: 'cash-advances', label: 'Kasbon', file: 'rekap-kasbon', empty: 'Belum ada kasbon.', note: 'Memuat semua kasbon, tidak dibatasi tahun.',
    columns: [{ key: 'employee_name', label: 'Karyawan', sub: (r) => String(r.note ?? '') }, { key: 'status', label: 'Status', text: (r) => advanceStatus[String(r.status)] ?? String(r.status) },
      { key: 'amount', label: 'Kasbon', type: 'money' }, { key: 'monthly_deduction', label: 'Cicilan per bulan', type: 'money' }, { key: 'paid', label: 'Terbayar', type: 'money' }, { key: 'remaining', label: 'Sisa', type: 'money' }]
  },
  reimbursements: {
    id: 'reimbursements', label: 'Rekap per karyawan', file: 'rekap-reimbursement', empty: 'Belum ada reimbursement di tahun ini.',
    columns: [{ key: 'employee_name', label: 'Karyawan' }, { key: 'requests', label: 'Pengajuan', type: 'num', sum: true }, { key: 'pending', label: 'Menunggu', type: 'num', sum: true }, { key: 'approved', label: 'Disetujui', type: 'num', sum: true },
      { key: 'rejected', label: 'Ditolak', type: 'num', sum: true }, { key: 'total_approved', label: 'Total disetujui', type: 'money' }, { key: 'total_paid', label: 'Dibayar', type: 'money' }, { key: 'total_unpaid', label: 'Belum dibayar', type: 'money' }]
  }
};

/** Angka tanpa "Rp" supaya tabel ringkas; satuannya ditulis sekali di bawah tabel. */
export const num = (n: unknown) => (Number(n) || 0).toLocaleString('id-ID');
export const cell = (c: Column, r: Row) => (c.type ? num(r[c.key]) : c.text ? c.text(r) : String(r[c.key] || '—'));
export const visibleColumns = (cols: Column[], rows: Row[], ias: boolean) => cols.filter((c) => (!c.ias || ias) && (!c.optional || rows.some((r) => Number(r[c.key]))));
export const total = (c: Column, rows: Row[]) => (c.type === 'money' || c.sum ? num(rows.reduce((n, r) => n + (Number(r[c.key]) || 0), 0)) : '');
export const matches = (cols: Column[], r: Row, q: string) => cols.filter((c) => !c.type).map((c) => `${cell(c, r)} ${c.sub?.(r) ?? ''}`).join(' ').toLowerCase().includes(q.trim().toLowerCase());

export type A1 = {
  employee_id: string; employee_name: string; npwp?: string; ptkp_status: string; number: string; months: number; gross: number; biaya_jabatan: number; pension: number;
  net: number; pkp: number; pph_terutang: number; pph_withheld: number;
};
/** Selisih PPh setahun: positif = kurang potong, negatif = lebih potong. */
export const a1Diff = (a: A1) => a.pph_terutang - a.pph_withheld;
