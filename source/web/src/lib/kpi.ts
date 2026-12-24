// Tipe dan format KPI yang dipakai halaman /kpi dan komponennya.
export type Source = 'manual' | 'attendance' | 'punctuality' | 'tasks';
export type Direction = 'higher' | 'lower';
export type Ref = { id: string; name: string };
export type Indicator = {
  id: string; code: string; name: string; unit: string; weight: number; is_active: boolean;
  target: number | null; direction: Direction; source: Source;
  department_id: string | null; department_name: string; position_id: string | null; position_name: string;
};
export type EvalItem = {
  indicator_id: string | null; indicator_name: string; unit: string; weight: number;
  target: number | null; actual: number | null; direction: Direction; source: Source; score: number | null; note: string;
};
export type Evaluation = { id: string; employee_id: string; period: string; total_score: number; grade: string; note: string; items?: EvalItem[] };
export type EmployeeScore = {
  employee_id: string; employee_no: string; name: string; department: string; position: string;
  evaluation_id: string | null; score: number | null; grade: string; previous_score: number | null;
};
export type Average = { name: string; average: number | null; count: number };
export type Summary = {
  period: string; periods: string[]; departments: Ref[]; positions: Ref[];
  employees: EmployeeScore[]; trend: Average[]; indicators: Average[];
};

export const sourceLabels: Record<Source, string> = { manual: 'Diisi penilai', attendance: 'Kehadiran', punctuality: 'Ketepatan waktu masuk', tasks: 'Penyelesaian tugas' };
export const gradeTones: Record<string, string> = { A: 'badge-success', B: 'badge-info', C: 'badge-warning', D: 'badge-danger' };
export const num = (v: number | null | undefined, digits = 2) => (v == null ? '—' : v.toLocaleString('id-ID', { maximumFractionDigits: digits }));

/** 2026-12 → "Des 2026", 2026-Q4 → "Triwulan 4 2026", 2026-S2 → "Semester 2 2026"; format lain tampil apa adanya. */
export function periodLabel(p: string): string {
  const m = /^(\d{4})(?:-(\d{2}|[QS]\d))?$/.exec(p);
  if (!m) return p;
  const [, y, part] = m;
  if (!part) return `Tahun ${y}`;
  if (part[0] === 'Q') return `Triwulan ${part[1]} ${y}`;
  if (part[0] === 'S') return `Semester ${part[1]} ${y}`;
  return new Date(Number(y), Number(part) - 1, 1).toLocaleDateString('id-ID', { month: 'short', year: 'numeric' });
}

/** Pilihan periode: 12 bulan, 5 triwulan, 3 semester, 2 tahun terakhir, ditambah periode lain yang sudah punya penilaian. */
export function periodOptions(used: string[], now = new Date()): string[] {
  const y = now.getFullYear(), m = now.getMonth();
  const back = (n: number, size: number, fmt: (year: number, i: number) => string) =>
    Array.from({ length: n }, (_, k) => {
      const at = y * (12 / size) + Math.floor(m / size) - k;
      return fmt(Math.floor(at / (12 / size)), (at % (12 / size)) + 1);
    });
  const list = [
    ...back(12, 1, (a, i) => `${a}-${String(i).padStart(2, '0')}`),
    ...back(5, 3, (a, i) => `${a}-Q${i}`),
    ...back(3, 6, (a, i) => `${a}-S${i}`),
    ...back(2, 12, (a) => String(a))
  ];
  return [...new Set([...list, ...used])];
}

/** Pratinjau skor saat mengisi; nilai resmi dihitung server dengan rumus yang sama (kpi.scoreOf). */
export function itemScore(it: EvalItem): number | null {
  if (it.target == null) return it.score;
  if (it.actual == null) return null;
  const ratio = it.direction === 'lower' ? (it.actual <= it.target ? 1 : it.target / it.actual) : it.actual / it.target;
  return Math.round(Math.min(ratio, 1) * 100);
}
export function totalScore(items: EvalItem[]): number | null {
  let sum = 0, weight = 0;
  for (const it of items) {
    const s = itemScore(it);
    if (s == null) continue;
    sum += s * it.weight;
    weight += it.weight;
  }
  return weight ? sum / weight : null;
}
export const targetText = (x: { target: number | null; direction: Direction; unit: string }) =>
  x.target == null ? 'Skor 0–100' : `${x.direction === 'lower' ? '≤' : '≥'} ${num(x.target)}${x.unit === '%' ? '%' : x.unit ? ` ${x.unit}` : ''}`;
