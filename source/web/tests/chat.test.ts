import { expect, test } from 'bun:test';

(globalThis as { $state?: unknown }).$state ??= (v: unknown) => v; // rune tanpa kompiler
const { fromChat, panelSrc } = await import('../src/lib/chat.svelte.ts');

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
