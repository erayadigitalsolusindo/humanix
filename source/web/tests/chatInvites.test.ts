import { expect, test } from 'bun:test';
import { chunks, inviteCsv, inviteTsv, suggestUsername, type Candidate, type Invited } from '../src/lib/chatInvites';

const who = (id: string, name: string): Candidate => ({ id, employee_no: `E${id}`, name, department: 'IGD' });

test('daftar dipecah tanpa ada yang hilang', () => {
  expect(chunks([1, 2, 3, 4, 5], 2)).toEqual([[1, 2], [3, 4], [5]]);
  expect(chunks([], 2)).toEqual([]);
});

test('ekspor hanya memuat yang mendapat link; kutip, koma, dan rumus aman', () => {
  const people = [who('1', 'Budi, "S"'), who('2', 'Ani'), who('3', '=HYPERLINK("x")'), who('4', 'Cici')];
  const links: Record<string, Invited> = {
    1: { employee_id: '1', status: 'created', url: 'https://c.test/#hubungkan=a' },
    2: { employee_id: '2', status: 'linked' },
    3: { employee_id: '3', status: 'created', url: 'https://c.test/#hubungkan=b' },
  };
  expect(inviteCsv(people, links)).toBe('\ufeffNomor,Nama,Departemen,Link undangan\r\nE1,"Budi, ""S""",IGD,https://c.test/#hubungkan=a\r\nE3,"\'=HYPERLINK(""x"")",IGD,https://c.test/#hubungkan=b');
  expect(inviteTsv(people, links).split('\n').map((l) => l.split('\t').length)).toEqual([4, 4, 4]);
});

test('username awal dari email, atau dari nama', () => {
  expect(suggestUsername('Budi.Santoso+x@pt.test', 'Budi')).toBe('budi_santoso_x');
  expect(suggestUsername('', 'Ngo\u0323c A\u0301nh, S.Kep')).toBe('ngoc_anh_s_kep');
  expect(suggestUsername('ab@pt.test', 'X')).toBe('');
  expect(suggestUsername('a'.repeat(31) + '.b@pt.test', '')).toBe('a'.repeat(31));
});
