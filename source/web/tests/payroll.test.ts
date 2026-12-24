import { expect, test } from 'bun:test';
import { adjusted, slip, trend, type Item, type Run } from '../src/lib/payroll';

test('slip: pendapatan − potongan − pajak = gaji bersih, iuran perusahaan & DTP hanya informasi', () => {
  const b = (kind: string, amount: number) => ({ code: kind, name: kind, kind, amount });
  const it = { pph21: 100, pph_dtp: 40, net_pay: 5490, breakdown: [b('earning', 5000), b('overtime', 500), b('reimbursement', 300), b('alpa', 100), b('kasbon', 50), b('bpjs', 100), b('bpjs_company', 400), b('tax_dtp', 40)] } as unknown as Item;
  const s = slip(it), sum = (l: { amount: number }[]) => l.reduce((n, x) => n + x.amount, 0);
  expect(sum(s.earnings) - sum(s.deductions) - s.tax).toBe(it.net_pay);
  expect(s.info.length).toBe(2);
});

test('penyesuaian gaji massal', () => {
  expect(adjusted(5_000_000, 'percent', 7.5)).toBe(5_375_000);
  expect(adjusted(300_000, 'add', -400_000)).toBe(0);
  expect(adjusted(1, 'set', 250_000)).toBe(250_000);
});

test('tren hanya memuat gaji bulanan final', () => {
  const r = (period: string, run_type: string, status: string) => ({ period, run_type, status }) as Run;
  expect(trend([r('2026-12', 'monthly', 'draft'), r('2026-11', 'monthly', 'finalized'), r('2026-11', 'thr', 'finalized'), r('2026-10', 'monthly', 'finalized'), r('2026-09', 'monthly', 'cancelled')]).map((x) => x.period)).toEqual(['2026-10', '2026-11']);
});
