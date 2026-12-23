// Kamus mini berbahasa Indonesia. Antarmukanya sama dengan IAS supaya komponen bersama
// (SelectSearch, DatePicker, Alerts, enhance, wins) identik di kedua proyek.
export type Key = string;
export const i18n = { locale: 'id' };

const dict: Record<string, string> = {
  'app.hr': 'Human Resource',
  'app.hr.desc': 'Karyawan, kehadiran, cuti, dan penggajian.',
  'app.ias': 'IAS (Intelligent Accounting System)',
  'app.ias.short': 'Keuangan (IAS)',
  'app.ias.desc': 'Keuangan: akuntansi, kas & bank, dan pajak.',
  'sel.search': 'Cari pilihan…',
  'sel.none': 'Tidak ada pilihan yang cocok.',
  'sel.more': 'Ketik untuk mencari yang lain.',
  'bank.choose': '— pilih —',
  'alert.info': 'Info',
  'alert.success': 'Berhasil',
  'alert.warning': 'Perhatian',
  'alert.danger': 'Bahaya',
  'alert.yes': 'Ya, lanjutkan',
  'alert.no': 'Batal',
  'win.close': 'Tutup',
  'win.free': 'Jendela bebas',
  'win.one': 'Satu jendela',
  'win.two': 'Dua kolom',
  'win.oneTwo': 'Satu + dua',
  'win.four': 'Empat jendela (2×2)',
  'tab.close': 'Tutup',
  'tab.others': 'Tutup tab lainnya',
  'tab.right': 'Tutup tab di sebelah kanan',
  'tab.left': 'Tutup tab di sebelah kiri',
  'tab.all': 'Tutup semua tab',
  'tf.search': 'Cari di tabel…',
  'tf.all': 'Semua',
  'tf.of': 'dari',
  'tf.rows': 'baris',
  'tf.reset': 'Reset filter',
  'dp.today': 'Hari ini',
  'dp.now': 'Sekarang',
  'dp.clear': 'Hapus',
  'dp.hour': 'Jam',
  'dp.min': 'Menit'
};
export const t = (k: Key): string => dict[k] ?? k;
