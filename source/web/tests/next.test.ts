import { expect, test } from 'bun:test';
import { safeNext, webUrl } from '../src/lib/next';

test('safeNext menerima path lokal', () => {
  for (const ok of ['/', '/payroll?tab=run#x', '/sso/authorize?redirect_uri=https%3A%2F%2Fias.test%2Fcb&state=a']) expect(safeNext(ok)).toBe(ok);
});

test('safeNext menolak alamat berbahaya', () => {
  for (const bad of [null, '', 'payroll', 'https://evil.test', 'javascript:alert(1)', '//evil.test', '///evil.test', '/\\evil.test', '\\\\evil.test', '/a\\b',
    '/\t/evil.test', '\t//evil.test', '/\n/evil.test', '/a\r\nb', '/a\n', '/a\0', '/a\x7f', '/a\x85', ' /a']) expect(safeNext(bad)).toBe('');
});

test('webUrl hanya meloloskan http(s)', () => {
  for (const ok of ['https://chat.contoh.id/a?b=1', 'http://localhost:9000/x', 'HTTPS://a.id']) expect(webUrl(ok)).toBe(ok);
  for (const bad of ['', 'javascript:alert(1)', ' javascript:alert(1)', 'java\nscript:alert(1)', 'data:text/html,x', 'blob:https://hr/x', '//evil.test', '/logout', ' https://a.id']) expect(webUrl(bad)).toBe('');
});
