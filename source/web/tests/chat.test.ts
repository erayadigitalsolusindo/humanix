import { afterEach, beforeEach, expect, test } from 'bun:test';

(globalThis as { $state?: unknown }).$state ??= (v: unknown) => v; // rune tanpa kompiler
const { chat, endChat, keepPlace, lastPlace, narrowed, resumeChat, startChat } = await import('../src/lib/chat.svelte.ts');
const { refresh, setServer, setTokens, usePanel } = await import('../src/lib/erachat/api.ts');

const g = globalThis as unknown as { localStorage?: unknown; fetch: unknown }, URL_ = 'https://chat.contoh.id';
let kept: Map<string, string>, sent: { path: string; init: RequestInit }[], oldStorage: PropertyDescriptor | undefined, oldFetch: unknown;
beforeEach(() => {
  kept = new Map(); sent = [];
  oldStorage = Object.getOwnPropertyDescriptor(g, 'localStorage'); oldFetch = g.fetch;
  Object.defineProperty(g, 'localStorage', { configurable: true, value: { getItem: (k: string) => kept.get(k) ?? null, setItem: (k: string, v: string) => void kept.set(k, v), removeItem: (k: string) => void kept.delete(k) } });
  g.fetch = async (path: string, init: RequestInit) => { sent.push({ path, init }); return Response.json({ ended: true }); };
});
afterEach(() => { if (oldStorage) Object.defineProperty(g, 'localStorage', oldStorage); else delete g.localStorage; g.fetch = oldFetch; chat.session = null; });
const keyOf = (i: number) => (sent[i].init.headers as Record<string, string>)['X-Erachat-Panel'];

test('tab baru dengan login HR yang sama memakai sesi panel yang sama', () => {
  startChat(URL_, 'a');
  const { key } = chat.session!;
  chat.session = null; // tab baru
  resumeChat('a');
  expect(chat.session!.key).toBe(key);
  startChat(URL_, 'b');
  expect(chat.session!.key).not.toBe(key);
});

test('keluar dari HR mengakhiri sesi EraChat, langsung ke server EraChat', async () => {
  startChat(URL_, 'a');
  const { key } = chat.session!;
  setTokens({ access_token: 'x' });
  await endChat();
  expect(chat.session).toBeNull();
  expect(kept.size).toBe(0);
  expect(sent.map((s) => s.path)).toEqual([`${URL_}/api/v1/auth/logout`, `${URL_}/api/v1/auth/panel/end`]);
  expect((sent[0].init.headers as Record<string, string>).Authorization).toBe('Bearer x');
  expect(keyOf(1)).toMatch(/^[\w-]{36}$/);
  expect(keyOf(1)).not.toBe(key); // key yang sama tidak mengakhiri apa pun
  expect(sent[1].init.credentials).toBe('include');
  await endChat(); // sudah berakhir: tidak ada yang dikirim lagi
  expect(sent.length).toBe(2);
});

test('tempat terakhir hanya untuk akun yang sama, dan hilang saat keluar', async () => {
  const old = Object.getOwnPropertyDescriptor(g, 'sessionStorage');
  Object.defineProperty(g, 'sessionStorage', { configurable: true, value: g.localStorage });
  try {
    startChat(URL_, 'a');
    const place = { account: 'a', open: true, active: 'c1', drafts: { c1: 'belum dikirim' }, spot: null };
    keepPlace(place);
    expect(lastPlace('a')).toEqual(place);
    expect(lastPlace('b')).toBeNull();
    await endChat();
    expect(lastPlace('a')).toBeNull();
    expect(kept.size).toBe(0);
  } finally { if (old) Object.defineProperty(g, 'sessionStorage', old); else delete (g as { sessionStorage?: unknown }).sessionStorage; }
});

test('masuk di HR = masuk di Chat, dan setelah keluar tidak masuk lagi', async () => {
  g.fetch = async (path: string, init: RequestInit) => {
    sent.push({ path, init });
    if (path.endsWith('/panel/refresh')) return new Response('{}', { status: 401 });
    return Response.json(path.endsWith('/me/erachat/panel') ? { pass: 'izin' } : path.endsWith('/panel/signin') ? { access_token: '' } : { ended: true });
  };
  startChat(URL_, 'a');
  const { key } = chat.session!;
  setServer(URL_); usePanel(key); // seperti ChatPanel
  expect(await refresh()).toBe(true);
  expect(sent.map((s) => s.path)).toEqual([`${URL_}/api/v1/auth/panel/refresh`, '/api/v1/me/erachat/panel', `${URL_}/api/v1/auth/panel/signin`]);
  expect(JSON.parse(sent[1].init.body as string)).toEqual({ key });
  expect(JSON.parse(sent[2].init.body as string).pass).toBe('izin');
  await endChat();
  sent.length = 0;
  expect(await refresh()).toBe(false);
  expect(sent.length).toBe(1); // izin baru tidak diminta
});

test('sisa panel akun HR lain diakhiri, bukan dipakai', async () => {
  startChat(URL_, 'a');
  chat.session = null;
  setTokens({ access_token: '' });
  resumeChat('b');
  await Bun.sleep(0);
  expect(chat.session).toBeNull();
  expect(sent.map((s) => s.path)).toEqual([`${URL_}/api/v1/auth/panel/end`]);
});

test('Chat hanya menyala bila header CSP server menyebut alamat tujuannya', async () => {
  const deploy = `${import.meta.dir}/../../deploy`;
  for (const f of ['aapanel/apache-site.conf', 'aapanel/nginx-site.conf', 'gateway/sites/hr.caddy']) {
    const csp = (await Bun.file(`${deploy}/${f}`).text()).match(/^[^#\n]*Content-Security-Policy "(.*)"/m)![1].replaceAll('{$ERACHAT_ORIGIN}', '');
    expect(narrowed(csp)).toBe(true);
  }
  expect(narrowed("frame-ancestors 'self', connect-src 'self' https://chat.contoh.id")).toBe(true); // dua header digabung peramban
  for (const csp of [null, '', "frame-src 'self' https://chat.contoh.id; frame-ancestors 'self'", "connect-src 'self' https: wss:", 'connect-src *', "connect-src 'self' https:"]) expect(narrowed(csp)).toBe(false);
});
