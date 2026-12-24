// Tipe dan aturan tampilan halaman /tasks.
export type Client = { id: string; name: string; contact_name?: string; contact_email?: string; phone?: string; note?: string; is_active: boolean; open_tasks: number; visits: number; last_visit_at?: string };
export type Task = {
  id: string; client_id?: string; client_name?: string; title: string; description?: string; status: string; due_date?: string;
  assigned_employee_id?: string; assigned_name?: string; tracked_minutes: number;
};
export type TimeEntry = { id: string; employee_id: string; employee_name?: string; task: string; task_id?: string; note?: string; started_at: string; ended_at?: string; minutes?: number };

/** Urutan kolom papan; next = tombol pindah di kartu. */
export const columns = [
  { id: 'todo', label: 'Belum dikerjakan', next: 'in_progress', action: 'Mulai kerjakan' },
  { id: 'in_progress', label: 'Dikerjakan', next: 'done', action: 'Tandai selesai' },
  { id: 'done', label: 'Selesai', next: 'in_progress', action: 'Buka lagi' }
];

export type Due = 'late' | 'soon' | 'later' | '';
/** Tenggat YYYY-MM-DD terhadap hari ini (WIB): soon = hari ini sampai 7 hari lagi. Tugas selesai tidak punya tenggat aktif. */
export function due(t: Pick<Task, 'due_date' | 'status'>, today: string): Due {
  if (!t.due_date || t.status === 'done') return '';
  const days = (Date.parse(t.due_date) - Date.parse(today)) / 86_400_000;
  return days < 0 ? 'late' : days <= 7 ? 'soon' : 'later';
}
export function dueText(t: Pick<Task, 'due_date' | 'status'>, today: string): string {
  const days = Math.round((Date.parse(t.due_date ?? today) - Date.parse(today)) / 86_400_000);
  const date = new Date(t.due_date ?? today).toLocaleDateString('id-ID', { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'UTC' });
  if (t.status === 'done') return date;
  return days < 0 ? `Terlambat ${-days} hari` : days === 0 ? 'Hari ini' : days === 1 ? 'Besok' : date;
}
