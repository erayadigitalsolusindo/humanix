import { api } from '#lib/api';

// Label dan format data karyawan yang dipakai daftar & detail karyawan.
export const employmentLabels: Record<string, string> = { permanent: 'Tetap', contract: 'Kontrak', intern: 'Magang', daily: 'Harian' };

export const initials = (name: string) => name.split(/\s+/).filter(Boolean).slice(0, 2).map((p) => p[0].toUpperCase()).join('');

/** YYYY-MM-DD atau ISO → "12 Jan 2024"; kosong → "—". */
export const fmtDate = (d?: string | null) => (d ? new Date(d).toLocaleDateString('id-ID', { day: 'numeric', month: 'short', year: 'numeric' }) : '—');

/** Lama bekerja sejak join (YYYY-MM-DD) sampai until: "2 th 3 bl". */
export function tenure(join: string, until = new Date()): string {
  const [y, m, d] = join.split('-').map(Number);
  const months = (until.getFullYear() - y) * 12 + until.getMonth() + 1 - m - (until.getDate() < d ? 1 : 0);
  if (!(months >= 0)) return 'Belum mulai';
  if (months === 0) return '< 1 bl';
  return [months >= 12 && `${Math.floor(months / 12)} th`, months % 12 > 0 && `${months % 12} bl`].filter(Boolean).join(' ');
}

export type EmployeeOption = { id: string; name: string; employee_no: string };

/** Semua karyawan aktif untuk pemilih; API membatasi 200 per halaman. */
export async function activeEmployees<T extends EmployeeOption = EmployeeOption>(): Promise<T[]> {
  const out: T[] = [];
  for (let page = 1; ; page++) {
    const r = await api<{ items: T[] }>(`/api/v1/employees?status=active&limit=200&page=${page}`);
    out.push(...r.items);
    if (r.items.length < 200) return out;
  }
}
