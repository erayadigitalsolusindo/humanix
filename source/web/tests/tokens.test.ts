import { afterAll, beforeEach, expect, test } from 'bun:test';

// Peramban tiruan: satu cookie dan satu localStorage untuk semua tab; tiap tab = satu salinan modul.
const g = globalThis as Record<string, unknown>;
const real = new Map(['localStorage', 'navigator', 'fetch', 'location'].map((k) => [k, Object.getOwnPropertyDescriptor(g, k)]));
const set = (k: string, value: unknown) => Object.defineProperty(g, k, { configurable: true, writable: true, value });
afterAll(() => real.forEach((d, k) => (d ? Object.defineProperty(g, k, d) : delete g[k])));

const kept = new Map<string, string>();
let cookie = '', valid = '', seq = 0, online = true, who = { sub: 'a', cid: 'c', sid: 's' }, reloads = 0;
let sent: { path: string; body: Record<string, unknown> }[] = [];
let chain: Promise<unknown> = Promise.resolve();
const jwt = () => `h.${btoa(JSON.stringify(who))}.s`;

set('localStorage', { getItem: (k: string) => kept.get(k) ?? null, setItem: (k: string, v: string) => void kept.set(k, v), removeItem: (k: string) => void kept.delete(k) });
set('navigator', { locks: { request: (_: string, run: () => Promise<unknown>) => { const p = chain.then(run); chain = p.catch(() => undefined); return p; } } });
set('location', { reload: () => void reloads++ });
set('fetch', async (url: string, init: RequestInit) => {
  const path = url.split('/').pop()!, body = JSON.parse(init.body as string), token = body.refresh_token || cookie;
  sent.push({ path, body });
  await Bun.sleep(2);
  if (!online) throw new TypeError('offline');
  expect(new Headers(init.headers).get('X-Web-Session')).toBe('1');
  if (path === 'logout') { cookie = valid = ''; return Response.json({}); }
  if (!token || token !== valid) return new Response('{}', { status: 401 });
  await Bun.sleep(2);
  cookie = valid = `r${++seq}`; // sekali pakai
  return Response.json({ access_token: jwt() });
});
let tabs = 0;
const tab = (): Promise<typeof import('../src/lib/tokens.ts')> => import(`../src/lib/tokens.ts?tab=${++tabs}`);

beforeEach(() => { kept.clear(); sent = []; cookie = valid = 'awal'; online = true; reloads = 0; who = { sub: 'a', cid: 'c', sid: 's' }; });

test('dua tab merotasi bersamaan tanpa saling mengeluarkan; satu tab hanya mengirim satu permintaan', async () => {
  const a = await tab(), b = await tab();
  expect(await Promise.all([a.refreshTokens(), a.refreshTokens(), b.refreshTokens()])).toEqual([true, true, true]);
  expect(sent.length).toBe(2);
  expect(a.getAccessToken()).toBe(jwt());
  expect([...kept.keys()]).toEqual([]); // tidak ada token di localStorage
});

test('logout menunggu rotasi yang sedang berjalan, jadi cookie baru ikut mati', async () => {
  const a = await tab(), b = await tab();
  const turning = b.refreshTokens();
  expect(await a.endSession(false)).toBe(true);
  await turning;
  expect([cookie, a.getAccessToken()]).toEqual(['', '']);
  expect(await a.refreshTokens()).toBe(false);
});

test('logout saat koneksi putus dikirim dulu sebelum cookie-nya dipakai lagi', async () => {
  const a = await tab();
  await a.refreshTokens();
  online = false;
  expect(await a.endSession(true)).toBe(false);
  expect(await (await tab()).refreshTokens()).toBe(false);
  online = true;
  sent = [];
  expect(await (await tab()).refreshTokens()).toBe(false);
  expect(sent.map((s) => s.path)).toEqual(['logout', 'refresh']);
  expect(sent[0].body).toEqual({ idle: true });
  valid = cookie = 'baru';
  await a.startSession(async () => ({ access_token: jwt() }));
  expect(await a.refreshTokens()).toBe(true);
});

test('koneksi putus tidak mengeluarkan; sesi yang dicabut mengeluarkan', async () => {
  const a = await tab();
  await a.refreshTokens();
  online = false;
  expect(await a.refreshTokens()).toBe(false);
  expect(a.getAccessToken()).not.toBe('');
  online = true;
  valid = '';
  expect(await a.refreshTokens()).toBe(false);
  expect(a.getAccessToken()).toBe('');
});

test('akun atau perusahaan diganti di tab lain: halaman dimuat ulang, token barunya tidak dipakai', async () => {
  for (const other of [{ sub: 'b' }, { cid: 'lain' }]) {
    const a = await tab();
    who = { sub: 'a', cid: 'c', sid: 's' };
    await a.refreshTokens();
    const mine = a.getAccessToken();
    who = { ...who, ...other };
    reloads = 0;
    void a.refreshTokens();
    await Bun.sleep(20);
    expect([reloads, a.getAccessToken()]).toEqual([1, mine]);
    chain = Promise.resolve(); // halaman yang dimuat ulang melepas kuncinya
  }
});

test('sesi versi lama di localStorage pindah ke cookie', async () => {
  kept.set('eraya_hr_access', 'x').set('eraya_hr_refresh', 'lama');
  cookie = ''; valid = 'lama';
  expect(await (await tab()).refreshTokens()).toBe(true);
  expect([sent[0].body.refresh_token, kept.size, cookie]).toEqual(['lama', 0, valid]);
});
