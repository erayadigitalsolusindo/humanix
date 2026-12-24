import { expect, test } from 'bun:test';
import { mmss, secondsLeft, staleMarks } from '../src/lib/idle';

test('hitung mundur sesi', () => {
	const full = 30 * 60, ms = full * 1000, t0 = 1_000_000;
	expect(secondsLeft(0, t0, full)).toBe(full); // belum ada catatan
	expect(secondsLeft(t0, t0, full)).toBe(full);
	expect(secondsLeft(t0, t0 + ms - 1, full)).toBe(1); // belum habis = belum nol
	expect(secondsLeft(t0, t0 + ms, full)).toBe(0);
	expect(secondsLeft(t0, t0 + 10 * ms, full)).toBe(0); // laptop bangun dari tidur
	expect(secondsLeft(t0 + 5000, t0, full)).toBe(full); // jam komputer mundur
	expect([mmss(900), mmss(61), mmss(0), mmss(28800)]).toEqual(['15:00', '01:01', '00:00', '480:00']);
});

test('catatan sesi lama saat login baru', () => {
	const pin = { id: 'a', has_pin: true, idle_action: 'lock' } as const, noPin = { ...pin, has_pin: false };
	expect(staleMarks('b s1', noPin, 's2')).toEqual({ idle: true, locked: true }); // akun lain di peramban yang sama
	expect(staleMarks('b s1', pin, 's2')).toEqual({ idle: true, locked: true });
	expect(staleMarks('a s1', noPin, 's2').idle).toBe(true); // login ulang lewat SSO
	expect(staleMarks('', noPin, 's2').idle).toBe(true); // peramban dari sebelum catatan ini ada
	expect(staleMarks('a s1', noPin, 's1').idle).toBe(false); // sesi yang sama tetap habis
	expect(staleMarks('a s1', pin, 's2')).toEqual({ idle: false, locked: false }); // PIN tidak bisa dilewati lewat SSO
	expect(staleMarks('', pin, 's2')).toEqual({ idle: false, locked: false });
	expect(staleMarks('a s1', { ...pin, idle_action: 'logout' }, 's2')).toEqual({ idle: true, locked: false });
});
