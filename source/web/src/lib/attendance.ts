// Tipe, status, dan format laporan kehadiran (GET /api/v1/attendance/report). Semua jam dalam WIB.
export type Status = 'present' | 'late' | 'leave' | 'absent' | 'holiday' | 'off' | 'waiting' | 'upcoming';
export type Break = { reason: 'ibadah' | 'makan' | 'pribadi' | 'lainnya'; started_at: string; ended_at?: string };
export type Day = {
  date: string; status: Status; check_in_at?: string; check_out_at?: string; late_minutes?: number; early_leave_minutes?: number;
  work_minutes?: number; leave?: string; check_out_auto?: boolean; wfh?: boolean; breaks?: Break[];
};
export type Totals = { present: number; late: number; late_minutes: number; early_leave: number; leave: number; absent: number; work_minutes: number };
export type ReportEmployee = {
  id: string; employee_no: string; name: string; department: string; position: string;
  shift_name: string; shift_start: string; shift_end: string; days: Day[]; totals: Totals;
};
export type Report = { from: string; to: string; today: string; holidays: Record<string, string>; departments: { id: string; name: string }[]; employees: ReportEmployee[] };
export type CorrectionSeed = { employee_id: string; date: string; check_in: string; check_out: string };

// code = huruf di sel bulanan, supaya status tidak hanya dibedakan warna. color = warna tanda di grafik.
export const statusMeta: Record<Status, { label: string; code: string; badge: string; color: string }> = {
  present: { label: 'Hadir', code: 'H', badge: 'badge-success', color: '#17a267' },
  late: { label: 'Terlambat', code: 'T', badge: 'badge-warning', color: '#e08a00' },
  leave: { label: 'Cuti', code: 'C', badge: 'badge-info', color: '#2f7fd1' },
  absent: { label: 'Alpa', code: 'A', badge: 'badge-danger', color: '#dc2626' },
  waiting: { label: 'Belum masuk', code: '…', badge: 'badge-neutral', color: '#7a8aa3' },
  holiday: { label: 'Hari libur', code: 'L', badge: 'badge-neutral', color: '#7a8aa3' },
  off: { label: 'Tidak dijadwalkan', code: '', badge: 'badge-neutral', color: '#7a8aa3' },
  upcoming: { label: 'Belum tiba', code: '', badge: 'badge-neutral', color: '#7a8aa3' }
};
/** Status yang digambar di batang komposisi. */
export const charted: Status[] = ['present', 'late', 'leave', 'absent'];

const TZ = 'Asia/Jakarta';
export const wibToday = () => new Date().toLocaleDateString('sv-SE', { timeZone: TZ });
export const time = (iso?: string | null) => (iso ? new Date(iso).toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit', timeZone: TZ }) : '—');
/** Nilai untuk <input type="time">. */
export const timeInput = (iso?: string | null) => (iso ? new Date(iso).toLocaleTimeString('sv-SE', { hour: '2-digit', minute: '2-digit', timeZone: TZ }) : '');
export const duration = (min?: number) => (min ? `${Math.floor(min / 60)}j ${min % 60}m` : '—');

export const breakLabel: Record<Break['reason'], string> = { ibadah: 'Ibadah', makan: 'Makan', pribadi: 'Keperluan pribadi', lainnya: 'Lainnya' };
export const breakMinutes = (b: Break) => (b.ended_at ? Math.round((Date.parse(b.ended_at) - Date.parse(b.started_at)) / 60000) : 0);
/** "2 kali, 45 mnt"; istirahat yang masih berjalan belum dihitung menitnya. */
export function breakText(list?: Break[]): string {
  if (!list?.length) return '—';
  return `${list.length} kali, ${list.some((b) => !b.ended_at) ? 'masih berjalan' : `${list.reduce((n, b) => n + breakMinutes(b), 0)} mnt`}`;
}

const utc = (date: string) => new Date(`${date}T00:00:00Z`);
export const addDays = (date: string, n: number) => new Date(utc(date).getTime() + n * 86400000).toISOString().slice(0, 10);
export const longDate = (date: string) => utc(date).toLocaleDateString('id-ID', { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric', timeZone: 'UTC' });
export const weekday = (date: string) => utc(date).toLocaleDateString('id-ID', { weekday: 'short', timeZone: 'UTC' });
/** Senin = 0 … Minggu = 6. */
export const weekIndex = (date: string) => (utc(date).getUTCDay() + 6) % 7;

export const addMonths = (month: string, n: number) => {
  const [y, m] = month.split('-').map(Number);
  return new Date(Date.UTC(y, m - 1 + n, 1)).toISOString().slice(0, 7);
};
export const monthLabel = (month: string) => utc(`${month}-01`).toLocaleDateString('id-ID', { month: 'long', year: 'numeric', timeZone: 'UTC' });
export const monthDays = (month: string) => {
  const last = Number(addDays(`${addMonths(month, 1)}-01`, -1).slice(8));
  return Array.from({ length: last }, (_, i) => `${month}-${String(i + 1).padStart(2, '0')}`);
};

/** Jam sejak pukul 00.00 WIB tanggal itu; bisa di atas 24 untuk shift malam. */
export const hourOf = (iso: string, date: string) => (Date.parse(iso) - Date.parse(`${date}T00:00:00+07:00`)) / 3600000;
export function shiftHours(e: Pick<ReportEmployee, 'shift_start' | 'shift_end'>): [number, number] | null {
  if (!e.shift_start || !e.shift_end) return null;
  const h = (s: string) => Number(s.slice(0, 2)) + Number(s.slice(3, 5)) / 60;
  const a = h(e.shift_start), b = h(e.shift_end);
  return [a, b <= a ? b + 24 : b];
}

/** Jam WIB di tanggal presensi → ISO. Jam pulang yang tidak lebih besar dari jam masuk berarti esok harinya (shift malam). */
export function punchISO(date: string, checkIn: string, checkOut: string): [string | null, string | null] {
  const at = (d: string, t: string) => (t ? new Date(`${d}T${t}:00+07:00`).toISOString() : null);
  return [at(date, checkIn), at(checkIn && checkOut && checkOut <= checkIn ? addDays(date, 1) : date, checkOut)];
}

/** Jumlah tiap status pada satu tanggal, untuk seluruh karyawan. */
export function countDay(employees: ReportEmployee[], date: string): Record<Status, number> {
  const n = Object.fromEntries(Object.keys(statusMeta).map((k) => [k, 0])) as Record<Status, number>;
  for (const e of employees) {
    const d = e.days.find((x) => x.date === date);
    if (d) n[d.status]++;
  }
  return n;
}
/** Persen hadir dari yang wajib hadir (hadir + alpa); null = tidak ada yang wajib hadir. */
export const rate = (t: { present: number; absent: number }) => (t.present + t.absent ? (t.present / (t.present + t.absent)) * 100 : null);
export const pct = (v: number | null) => (v == null ? '—' : `${v.toLocaleString('id-ID', { maximumFractionDigits: 1 })}%`);
