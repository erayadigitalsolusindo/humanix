import { expect, test } from 'bun:test';
import { ago, duration, km } from '../src/lib/tracking';

test('umur lokasi', () => {
  const now = Date.parse('2026-12-24T10:00:00Z');
  expect(ago('2026-12-24T10:00:20Z', now)).toBe('baru saja'); // jam HP sedikit lebih cepat
  expect(ago('2026-12-24T09:55:00Z', now)).toBe('5 menit lalu');
  expect(ago('2026-12-24T07:59:00Z', now)).toBe('2 jam lalu');
  expect(ago(null, now)).toBe('belum ada lokasi');
});

test('jarak dan durasi', () => {
  expect(km(12_340)).toBe('12,3 km');
  expect(duration(0)).toBe('0 mnt');
  expect(duration(125)).toBe('2 j 5 mnt');
});
