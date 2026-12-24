import { expect, test } from 'bun:test';
import { orgChart } from '../src/lib/orgChart';

const dep = (id: string, parent_id: string | null = null, is_active = true) => ({ id, name: id, parent_id, is_active });
const pos = (id: string, department_id: string | null = null, is_active = true, parent_id: string | null = null) => ({ id, name: id, department_id, parent_id, is_active });
const emp = (id: string, department_id: string | null, position_id: string | null) => ({ id, name: id, employee_no: id, department_id, position_id, supervisor_id: null });

test('orgChart menyusun departemen, jabatan, dan anggota tanpa kehilangan karyawan', () => {
  const tree = orgChart(
    [dep('IT'), dep('Dev', 'IT'), dep('Kosong', null, false), dep('Lama', null, false)],
    [pos('Kepala', 'IT'), pos('Staf'), pos('Lepas'), pos('Arsip', 'IT', false)],
    [emp('a', 'IT', 'Kepala'), emp('b', 'Dev', 'Staf'), emp('c', 'Dev', null), emp('d', 'Lama', 'Staf'), emp('e', null, null)]
  );
  const brief = (n: (typeof tree)[number]): unknown => [n.name, n.roles.map((r) => `${r.name}:${r.people.map((p) => p.id)}`), n.children.map(brief)];
  expect(tree.map(brief)).toEqual([
    ['IT', ['Kepala:a'], [['Dev', ['Staf:b', 'Tanpa jabatan:c'], []]]],
    ['Lama', ['Staf:d'], []],
    ['Belum masuk departemen', ['Lepas:', 'Tanpa jabatan:e'], []]
  ]);
});

test('orgChart menyusun jenjang jabatan dan melewati atasan yang nonaktif', () => {
  const [it] = orgChart([dep('IT')], [pos('Staf', 'IT', true, 'Wakil'), pos('Wakil', 'IT', false, 'Kepala'), pos('Magang', 'IT', true, 'Staf'), pos('Kepala', 'IT')], []);
  expect(it.roleTree.map((r) => [r.id, r.children.map((c) => [c.id, c.children.map((x) => x.id)])])).toEqual([['Kepala', [['Staf', ['Magang']]]]]);
});
