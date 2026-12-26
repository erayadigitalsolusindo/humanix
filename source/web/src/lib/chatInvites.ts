export type Candidate = { id: string; employee_no: string; name: string; department: string };
export type Invited = { employee_id: string; status: 'created' | 'linked' | 'not_found' | 'failed'; url?: string };

export const MAX_INVITES = 50; // batas server per permintaan
export const chunks = <T>(list: T[], size: number): T[][] => Array.from({ length: Math.ceil(list.length / size) }, (_, i) => list.slice(i * size, (i + 1) * size));

// Awalan =, +, -, @ dibaca lembar kerja sebagai rumus.
const cell = (v: string) => (/^[=+\-@\t\r]/.test(v) ? `'${v}` : v);
const table = (people: Candidate[], links: Record<string, Invited>) => [
  ['Nomor', 'Nama', 'Departemen', 'Link undangan'],
  ...people.filter((p) => links[p.id]?.url).map((p) => [cell(p.employee_no), cell(p.name), cell(p.department), links[p.id].url!]),
];

/** Isian awal username EraChat: bagian depan email, atau namanya. '' bila keduanya terlalu pendek. */
export function suggestUsername(email: string, name: string): string {
  const clean = (s: string) => s.normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase().replace(/[^a-z0-9]+/g, '_').slice(0, 32).replace(/^_+|_+$/g, '');
  return [clean(email.split('@')[0]), clean(name)].find((s) => s.length >= 3) ?? '';
}

/** Diawali BOM, supaya Excel membaca huruf beraksen dengan benar. */
export const inviteCsv = (people: Candidate[], links: Record<string, Invited>) =>
  '\ufeff' + table(people, links).map((r) => r.map((v) => (/[",\r\n]/.test(v) ? `"${v.replaceAll('"', '""')}"` : v)).join(',')).join('\r\n');
/** Dipisah tab: menempel sebagai kolom di Excel dan Google Sheets. */
export const inviteTsv = (people: Candidate[], links: Record<string, Invited>) =>
  table(people, links).map((r) => r.map((v) => v.replace(/[\t\r\n]+/g, ' ')).join('\t')).join('\n');
