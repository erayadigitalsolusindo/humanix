import { expect, test } from 'bun:test';
import { addMonths, breakText, countDay, hourOf, monthDays, punchISO, rate, shiftHours, weekIndex, type ReportEmployee } from '../src/lib/attendance';

test('jam presensi memakai WIB dan shift malam pulang esok hari', () => {
  expect(punchISO('2026-12-31', '08:00', '16:00')).toEqual(['2026-12-31T01:00:00.000Z', '2026-12-31T09:00:00.000Z']);
  expect(punchISO('2026-12-31', '21:00', '07:00')).toEqual(['2026-12-31T14:00:00.000Z', '2027-01-01T00:00:00.000Z']);
  expect(punchISO('2026-12-31', '', '07:00')).toEqual([null, '2026-12-31T00:00:00.000Z']);
  expect(hourOf('2027-01-01T00:00:00Z', '2026-12-31')).toBe(31);
  expect(shiftHours({ shift_start: '21:00', shift_end: '07:00' })).toEqual([21, 31]);
  expect(shiftHours({ shift_start: '', shift_end: '' })).toBeNull();
});

test('kalender bulan', () => {
  expect(monthDays('2028-02').length).toBe(29);
  expect(monthDays('2026-12').at(-1)).toBe('2026-12-31');
  expect(addMonths('2026-12', 1)).toBe('2027-01');
  expect(addMonths('2026-01', -1)).toBe('2025-12');
  expect(weekIndex('2026-12-21')).toBe(0); // Senin
});

test('ringkasan', () => {
  const e = (status: string) => ({ days: [{ date: '2026-12-01', status }] }) as unknown as ReportEmployee;
  const n = countDay([e('present'), e('late'), e('late'), e('absent')], '2026-12-01');
  expect([n.present, n.late, n.absent, n.leave]).toEqual([1, 2, 1, 0]);
  expect(rate({ present: 3, absent: 1 })).toBe(75);
  expect(rate({ present: 0, absent: 0 })).toBeNull();
});

test('ringkasan istirahat', () => {
  const b = (started_at: string, ended_at?: string) => ({ reason: 'makan' as const, started_at, ended_at });
  expect(breakText()).toBe('—');
  expect(breakText([b('2026-12-01T05:00:00Z', '2026-12-01T05:30:00Z'), b('2026-12-01T08:00:00Z', '2026-12-01T08:15:00Z')])).toBe('2 kali, 45 mnt');
  expect(breakText([b('2026-12-01T05:00:00Z')])).toBe('1 kali, masih berjalan');
});
