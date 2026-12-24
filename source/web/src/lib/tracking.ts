// Tipe, label, dan format halaman /tracking.
export type Live = {
  session_id: string; employee_id: string; employee_name: string; department: string; start_at: string; distance_m: number; point_count: number;
  last_lat: number | null; last_lng: number | null; last_at: string | null; status: string; client_name?: string; visit_arrived_at?: string;
};
export type Session = { id: string; employee_name: string; department: string; start_at: string; end_at?: string | null; status: string; distance_m: number; point_count: number; visit_count: number };
export type Point = { latitude: number; longitude: number; accuracy_m: number; speed_mps?: number | null; recorded_at: string };
export type Visit = { id: string; client_name: string; latitude: number | null; longitude: number | null; arrived_at: string; left_at?: string | null; duration_min?: number | null; notes?: string };
export type Route = { session: Session; points: Point[]; visits: Visit[] };
export type ReportRow = { employee_id: string; employee_name: string; sessions: number; duration_min: number; distance_m: number; points: number; visits: number; visit_minutes: number };

/** Status posisi: label, badge, warna pin, arti. */
export const liveStatus: Record<string, { label: string; badge: string; color: string; help: string }> = {
  active: { label: 'Aktif', badge: 'badge-success', color: '#15803d', help: 'Mengirim lokasi dan berpindah' },
  idle: { label: 'Diam', badge: 'badge-warning', color: '#b45309', help: 'Tidak berpindah lebih dari 50 m selama 10 menit' },
  stale: { label: 'Sinyal hilang', badge: 'badge-danger', color: '#64748b', help: 'Lebih dari 15 menit tidak mengirim lokasi' },
  no_signal: { label: 'Belum ada lokasi', badge: 'badge-neutral', color: '#64748b', help: 'Sesi dimulai, lokasi pertama belum diterima' }
};

export const km = (m: number) => `${(m / 1000).toLocaleString('id-ID', { maximumFractionDigits: 1 })} km`;
export const duration = (min?: number | null) => (min == null ? '—' : min < 60 ? `${min} mnt` : `${Math.floor(min / 60)} j ${min % 60} mnt`);
const wib = (iso: string, opt: Intl.DateTimeFormatOptions) => new Date(iso).toLocaleString('id-ID', { timeZone: 'Asia/Jakarta', ...opt });
export const clock = (iso?: string | null) => (iso ? wib(iso, { hour: '2-digit', minute: '2-digit' }) : '—');
export const day = (iso: string) => wib(iso, { day: 'numeric', month: 'short', year: 'numeric' });
export function ago(iso: string | null | undefined, now: number): string {
  if (!iso) return 'belum ada lokasi';
  const min = Math.floor((now - Date.parse(iso)) / 60_000);
  return min < 1 ? 'baru saja' : min < 60 ? `${min} menit lalu` : min < 1440 ? `${Math.floor(min / 60)} jam lalu` : `${Math.floor(min / 1440)} hari lalu`;
}
