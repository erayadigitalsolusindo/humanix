import { expect, test } from 'bun:test';

(globalThis as { $state?: unknown }).$state ??= (v: unknown) => v; // rune tanpa kompiler
const { chat, fromChat, panelSrc, resumeChat, startChat } = await import('../src/lib/chat.svelte.ts');

test('hanya pesan dari iframe dan origin EraChat yang diterima', () => {
  const frame = {} as Window, src = panelSrc('https://chat.contoh.id', 'k');
  const msg = (data: unknown, origin = 'https://chat.contoh.id', source: unknown = frame) => fromChat({ data, origin, source } as MessageEvent, frame, src);
  const state = { erachat: 'state', unread: 3, ringing: true };
  expect(msg(state)).toEqual({ type: 'state', unread: 3, ringing: true });
  expect(msg({ erachat: 'state', unread: '<b>' })).toEqual({ type: 'state', unread: 0, ringing: false });
  expect(msg({ erachat: 'close' })).toEqual({ type: 'close' });
  expect(msg(state, 'https://chat.contoh.id.jahat.id')).toBeNull();
  expect(msg(state, undefined, {})).toBeNull();
  expect(msg({ erachat: 'lain' })).toBeNull();
  expect(msg(null)).toBeNull();
  expect(fromChat({ data: state, origin: 'https://chat.contoh.id', source: null } as MessageEvent, null, src)).toBeNull();
});

test('tab baru dengan login HR yang sama memakai panel yang sama', () => {
  const kept = new Map<string, string>(), g = globalThis as { localStorage?: unknown }, old = Object.getOwnPropertyDescriptor(g, 'localStorage');
  Object.defineProperty(g, 'localStorage', { configurable: true, value: { getItem: (k: string) => kept.get(k) ?? null, setItem: (k: string, v: string) => void kept.set(k, v) } });
  try {
    startChat('https://chat.contoh.id', 'a');
    const src = chat.src;
    chat.src = ''; // tab baru
    resumeChat('a');
    expect(chat.src).toBe(src);
    startChat('https://chat.contoh.id', 'b');
    expect(chat.src).not.toBe(src);
  } finally { if (old) Object.defineProperty(g, 'localStorage', old); else delete g.localStorage; }
});
