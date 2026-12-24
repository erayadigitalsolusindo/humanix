// Tipe, label, dan aturan status inventaris aset (halaman /assets).
export type Asset = {
  id: string; code: string; name: string; category: string; serial_no: string | null;
  purchase_date: string | null; purchase_price: number; condition: string; notes: string;
  employee_id: string | null; employee_name: string | null; assigned_at: string | null; department: string;
  status: 'active' | 'repair' | 'lost' | 'disposed'; location: string; warranty_until: string | null;
  useful_life_months: number; book_value: number; maintenance_cost: number; next_service_date: string | null;
};
export type Assignment = {
  id: string; asset_id: string; asset_code: string; asset_name: string; employee_id: string; employee_name: string;
  assigned_at: string; returned_at: string | null; note: string; return_condition: string; return_note: string;
};
export type Maintenance = { id: string; service_date: string; description: string; vendor: string; cost: number; next_service_date: string | null };

export const categories: Record<string, { label: string; icon: string }> = {
  laptop: { label: 'Laptop', icon: 'laptop' },
  kendaraan: { label: 'Kendaraan', icon: 'car' },
  elektronik: { label: 'Elektronik', icon: 'monitor' },
  perlengkapan: { label: 'Perlengkapan', icon: 'armchair' },
  lainnya: { label: 'Lainnya', icon: 'package' }
};
export const conditions: Record<string, [string, string]> = { good: ['Baik', 'badge-success'], fair: ['Cukup', 'badge-warning'], damaged: ['Rusak', 'badge-danger'] };
export const statuses: Record<string, string> = { active: 'Aktif', repair: 'Diperbaiki', lost: 'Hilang', disposed: 'Dilepas' };

/** Ketersediaan yang ditampilkan: aset aktif dibagi menjadi dipakai dan tersedia. */
export type Availability = 'held' | 'available' | 'repair' | 'lost' | 'disposed';
export const availability = (a: Pick<Asset, 'status' | 'employee_id'>): Availability => (a.status !== 'active' ? a.status : a.employee_id ? 'held' : 'available');
export const availabilityMeta: Record<Availability, [string, string]> = {
  held: ['Dipakai', 'badge-primary'], available: ['Tersedia', 'badge-success'], repair: ['Diperbaiki', 'badge-warning'], lost: ['Hilang', 'badge-danger'], disposed: ['Dilepas', 'badge-neutral']
};

const inDays = (today: string, n: number) => new Date(Date.parse(today) + n * 86400000).toISOString().slice(0, 10);

/** Hal yang perlu ditindaklanjuti; aset hilang/dilepas tidak ikut. today = YYYY-MM-DD. */
export function attention(a: Asset, today: string): { kind: 'service' | 'warranty' | 'damaged'; text: string }[] {
  if (a.status === 'lost' || a.status === 'disposed') return [];
  const soon = inDays(today, 30);
  const out: ReturnType<typeof attention> = [];
  if (a.next_service_date && a.next_service_date <= soon) out.push({ kind: 'service', text: a.next_service_date < today ? 'Servis terlambat' : 'Servis segera' });
  if (a.warranty_until && a.warranty_until >= today && a.warranty_until <= soon) out.push({ kind: 'warranty', text: 'Garansi segera habis' });
  if (a.condition === 'damaged') out.push({ kind: 'damaged', text: 'Rusak' });
  return out;
}

export const rp = (n: number | null | undefined) => 'Rp ' + (n ?? 0).toLocaleString('id-ID');
/** Tanggal hari ini di WIB (YYYY-MM-DD). */
export const todayWib = () => new Date().toLocaleDateString('sv-SE', { timeZone: 'Asia/Jakarta' });
