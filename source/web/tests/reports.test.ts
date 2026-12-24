import { expect, test } from 'bun:test';
import { a1Diff, matches, reports, total, visibleColumns, type A1 } from '../src/lib/reports';

test('kolom opsional dan IAS hanya tampil bila ada isinya', () => {
  const keys = (rows: Record<string, number>[], ias: boolean) => visibleColumns(reports.summary.columns, rows, ias).map((c) => c.key);
  expect(keys([{ pph26: 0 }], false)).not.toContain('pph26');
  expect(keys([{ pph26: 0 }, { pph26: 5 }], true)).toEqual(expect.arrayContaining(['pph26', 'ias_status']));
});

test('baris total: rupiah dijumlahkan, jumlah karyawan tidak (orang yang sama bisa ada di dua departemen)', () => {
  const rows = [{ department: 'A', employees: 2, gross: 1_000_000 }, { department: 'B', employees: 1, gross: 500_000 }];
  const col = (k: string) => reports.departments.columns.find((c) => c.key === k)!;
  expect(total(col('gross'), rows)).toBe('1.500.000');
  expect(total(col('employees'), rows)).toBe('');
});

test('pencarian mencakup keterangan kecil', () => {
  const r = { employee_name: 'Budi', npwp: '0123', withholder_name: 'RS' };
  expect(matches(reports.pph21.columns, r, '0123')).toBe(true);
  expect(matches(reports.pph21.columns, r, 'sari')).toBe(false);
});

test('selisih A1 positif = kurang potong', () => expect(a1Diff({ pph_terutang: 10, pph_withheld: 4 } as A1)).toBe(6));
