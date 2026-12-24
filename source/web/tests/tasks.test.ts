import { expect, test } from 'bun:test';
import { due, dueText } from '../src/lib/tasks';

const t = (due_date?: string, status = 'todo') => ({ due_date, status });
test('tenggat terhadap hari ini', () => {
  const today = '2026-12-24';
  expect(['2026-12-23', '2026-12-24', '2026-12-31', '2027-01-01'].map((d) => due(t(d), today))).toEqual(['late', 'soon', 'soon', 'later']);
  expect(due(t('2026-12-01', 'done'), today)).toBe(''); // sudah selesai, tidak terlambat lagi
  expect(due(t(), today)).toBe('');
  expect(dueText(t('2026-12-22'), today)).toBe('Terlambat 2 hari');
  expect(dueText(t('2026-12-25'), today)).toBe('Besok');
});
