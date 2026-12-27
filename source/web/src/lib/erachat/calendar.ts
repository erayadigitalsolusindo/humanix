// COPIED from EraChat (web/src/lib) by web/scripts/share-core.ts. Change it there, not here.
/** The days of a month in rows from Monday to Sunday; null fills the first and last row. */
export function monthDays(year: number, month: number): (Date | null)[] {
  const n = new Date(year, month + 1, 0).getDate();
  const out: (Date | null)[] = Array((new Date(year, month, 1).getDay() + 6) % 7).fill(null);
  for (let d = 1; d <= n; d++) out.push(new Date(year, month, d));
  while (out.length % 7) out.push(null);
  return out;
}

/** [start, end) of a local day. Not start + 24 h: some days are longer or shorter. */
export const dayRange = (d: Date): [Date, Date] => [new Date(d.getFullYear(), d.getMonth(), d.getDate()), new Date(d.getFullYear(), d.getMonth(), d.getDate() + 1)];
