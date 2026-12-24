import type { EmployeeOption } from '#lib/employee';

export type ChartDepartment = { id: string; name: string; parent_id: string | null; is_active: boolean };
export type ChartPosition = { id: string; name: string; department_id: string | null; parent_id: string | null; is_active: boolean };
export type ChartPerson = EmployeeOption & { department_id: string | null; position_id: string | null; supervisor_id: string | null };
/** id jabatan '' = karyawan tanpa jabatan; id departemen '' = belum masuk departemen. */
export type ChartRole = { id: string; name: string; people: ChartPerson[] };
export type ChartRoleNode = ChartRole & { children: ChartRoleNode[] };
export type ChartNode = { id: string; name: string; people: ChartPerson[]; roles: ChartRole[]; roleTree: ChartRoleNode[]; children: ChartNode[] };

/**
 * Pohon departemen; tiap departemen memuat jabatan miliknya (juga yang kosong) dan jabatan yang dipegang karyawannya.
 * Data nonaktif disembunyikan kecuali masih berisi karyawan atau sub-departemen.
 */
export function orgChart(departments: ChartDepartment[], positions: ChartPosition[], people: ChartPerson[]): ChartNode[] {
  const node = (id: string, name: string): ChartNode => {
    const mine = people.filter((p) => (p.department_id ?? '') === id);
    const roles = positions
      .map((p) => ({ id: p.id, name: p.name, people: mine.filter((e) => e.position_id === p.id), own: p.is_active && (p.department_id ?? '') === id }))
      // Jabatan tanpa departemen yang sudah dipegang orang tampil di departemen pemegangnya saja.
      .filter((r) => r.people.length > 0 || (r.own && (id !== '' || !people.some((e) => e.position_id === r.id))))
      .map(({ id, name, people }) => ({ id, name, people }));
    const none = mine.filter((e) => !e.position_id);
    if (none.length) roles.push({ id: '', name: 'Tanpa jabatan', people: none });
    return { id, name, people: mine, roles, roleTree: nest(roles), children: id ? level(id) : [] };
  };
  // Atasan yang tidak tampil di departemen ini (nonaktif atau beda departemen) dilewati ke atasan berikutnya.
  const nest = (roles: ChartRole[]): ChartRoleNode[] => {
    const nodes = new Map<string, ChartRoleNode>(roles.map((r) => [r.id, { ...r, children: [] }]));
    const top: ChartRoleNode[] = [];
    const parentOf = (id: string) => positions.find((p) => p.id === id)?.parent_id ?? '';
    for (const n of nodes.values()) {
      let up = n.id && parentOf(n.id);
      while (up && !nodes.has(up)) up = parentOf(up);
      (up ? nodes.get(up)!.children : top).push(n);
    }
    return top;
  };
  const level = (parent: string | null): ChartNode[] =>
    departments
      .filter((d) => d.parent_id === parent)
      .map((d) => ({ n: node(d.id, d.name), on: d.is_active }))
      .filter(({ n, on }) => on || n.people.length > 0 || n.children.length > 0)
      .map(({ n }) => n);
  const rest = node('', 'Belum masuk departemen');
  return [...level(null), ...(rest.roles.length ? [rest] : [])];
}
