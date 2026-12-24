import { expect, test } from 'bun:test';
import { itemScore, periodLabel, periodOptions, totalScore, type EvalItem } from '../src/lib/kpi';

const item = (x: Partial<EvalItem>): EvalItem => ({ indicator_id: 'a', indicator_name: 'a', unit: '', weight: 1, target: null, actual: null, direction: 'higher', source: 'manual', score: 0, note: '', ...x });

test('skor target sama dengan server', () => {
  expect(itemScore(item({ target: 50, actual: 45 }))).toBe(90);
  expect(itemScore(item({ target: 50, actual: 60 }))).toBe(100);
  expect(itemScore(item({ target: 4, actual: 5, direction: 'lower' }))).toBe(80);
  expect(itemScore(item({ target: 0, actual: 0, direction: 'lower' }))).toBe(100);
  expect(itemScore(item({ target: 0, actual: 1, direction: 'lower' }))).toBe(0);
  expect(itemScore(item({ target: 50 }))).toBeNull();
  expect(totalScore([item({ score: 90, weight: 40 }), item({ score: 80, weight: 60 }), item({ target: 5, weight: 99 })])).toBe(84);
  expect(totalScore([])).toBeNull();
});

test('pilihan periode mundur melewati tahun', () => {
  const p = periodOptions(['LAMA', '2026-01'], new Date(2026, 0, 15));
  expect(p.slice(0, 2)).toEqual(['2026-01', '2025-12']);
  expect(p).toContain('2025-Q4');
  expect(p).toContain('2025-S2');
  expect(p.filter((x) => x === '2026-01')).toHaveLength(1);
  expect(p.at(-1)).toBe('LAMA');
  expect(periodLabel('2026-Q4')).toBe('Triwulan 4 2026');
  expect(periodLabel('LAMA')).toBe('LAMA');
});
