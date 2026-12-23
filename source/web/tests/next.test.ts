import { expect, test } from 'bun:test';
import { safeNext } from '../src/lib/next';

test('safeNext menerima path lokal', () => {
  for (const ok of ['/', '/payroll?tab=run#x', '/sso/authorize?redirect_uri=https%3A%2F%2Fias.test%2Fcb&state=a']) expect(safeNext(ok)).toBe(ok);
});

test('safeNext menolak alamat berbahaya', () => {
  for (const bad of [null, '', 'payroll', 'https://evil.test', 'javascript:alert(1)', '//evil.test', '///evil.test', '/\\evil.test', '\\\\evil.test', '/a\\b',
    '/\t/evil.test', '\t//evil.test', '/\n/evil.test', '/a\r\nb', '/a\n', '/a\0', '/a\x7f', '/a\x85', ' /a']) expect(safeNext(bad)).toBe('');
});
