import { expect, test } from 'bun:test';
import { tenure } from '../src/lib/employee';

test('tenure menghitung masa kerja penuh per bulan', () => {
  const now = new Date(2026, 11, 24);
  for (const [join, want] of [['2024-09-24', '2 th 3 bl'], ['2024-09-25', '2 th 2 bl'], ['2024-12-24', '2 th'], ['2026-11-30', '< 1 bl'], ['2026-07-01', '5 bl'], ['2027-01-01', 'Belum mulai']]) expect(tenure(join, now)).toBe(want);
});
