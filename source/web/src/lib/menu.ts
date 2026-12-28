import { auth } from './auth.svelte';

// Menu per kelompok untuk peluncur menu dan judul jendela.
// perm = izin yang dibutuhkan agar menu tampil (salah satu cukup); tanpa perm = selalu tampil.
// owner = hanya pemilik organisasi. ias = hanya bila instalasi memakai IAS.
// Server tetap menolak akses tanpa izin; ini hanya menyembunyikan menu.
export type MenuItem = { href: string; icon: string; label: string; desc: string; perm?: string[]; owner?: boolean; ias?: boolean };
export const menu: { icon: string; label: string; desc: string; items: MenuItem[] }[] = [
  {
    icon: 'house', label: 'Dashboard', desc: 'Ringkasan karyawan dan kehadiran.',
    items: [{ href: '/', icon: 'house', label: 'Dashboard', desc: 'Kehadiran hari ini, pengajuan, dan statistik karyawan.' }]
  },
  {
    icon: 'users', label: 'Kepegawaian', desc: 'Data karyawan, struktur organisasi, dan kinerja.',
    items: [
      { href: '/employees', icon: 'users', label: 'Karyawan', desc: 'Data karyawan, kontrak, dan impor.', perm: ['employees:view'] },
      { href: '/org', icon: 'building-2', label: 'Organisasi', desc: 'Cabang, departemen, jabatan, shift, tim, dan lokasi presensi.', perm: ['organization:view'] },
      { href: '/recruitment', icon: 'briefcase', label: 'Rekrutmen', desc: 'Lowongan dan pelamar.', perm: ['recruitment:view'] },
      { href: '/kpi', icon: 'target', label: 'KPI', desc: 'Pantau kinerja karyawan terhadap target tiap periode.', perm: ['kpi:view'] },
      { href: '/assets', icon: 'package', label: 'Inventaris Aset', desc: 'Aset perusahaan dan serah terima ke karyawan.', perm: ['assets:view'] }
    ]
  },
  {
    icon: 'clock', label: 'Kehadiran', desc: 'Presensi, pelacakan lapangan, dan cuti.',
    items: [
      { href: '/attendance', icon: 'clock', label: 'Rekap Kehadiran', desc: 'Kehadiran harian, koreksi presensi, dan pengajuan WFH / WFA.', perm: ['attendance:view'] },
      { href: '/tracking', icon: 'map', label: 'Live Tracking', desc: 'Posisi, rute, dan kunjungan klien.', perm: ['tracking:view'] },
      { href: '/leave', icon: 'calendar-days', label: 'Cuti & Izin', desc: 'Pengajuan, saldo, dan carry-over cuti.', perm: ['leave:view'] },
      // Persetujuan selalu tampil: atasan langsung & penerima delegasi bisa menyetujui tanpa izin approve.
      { href: '/approvals', icon: 'circle-check', label: 'Persetujuan', desc: 'Pengajuan yang menunggu keputusan Anda.' },
      { href: '/tasks', icon: 'list-checks', label: 'Klien & Tugas', desc: 'Daftar klien, tugas, dan tenggat.', perm: ['tasks:view'] }
    ]
  },
  {
    icon: 'wallet', label: 'Penggajian', desc: 'Payroll, kas kecil, laporan, dan pajak.',
    items: [
      { href: '/payroll', icon: 'wallet', label: 'Payroll', desc: 'Run gaji, lembur, kasbon, dan slip.', perm: ['payroll:view', 'overtime:view', 'cash_advances:view'] },
      { href: '/petty-cash', icon: 'coins', label: 'Kas Kecil', desc: 'Saldo dan mutasi kas kecil.', perm: ['petty_cash:view'] },
      { href: '/reports', icon: 'chart-column', label: 'Laporan Payroll', desc: 'Ringkasan, PPh 21, BPJS, dan 1721-A1.', perm: ['reports:view', 'reimbursements:view'] },
      { href: '/settings/tax', icon: 'landmark', label: 'NPWP Pemotong', desc: 'Pemotong PPh 21 per cabang.', perm: ['tax_withholders:view'] }
    ]
  },
  {
    icon: 'settings', label: 'Pengaturan', desc: 'Anggota, pengumuman, dan integrasi.',
    items: [
      { href: '/companies', icon: 'building', label: 'Perusahaan', desc: 'Tambah dan ubah perusahaan.' },
      { href: '/settings/whitelabel', icon: 'palette', label: 'Whitelabel', desc: 'Nama, logo, warna, dan halaman login.', owner: true },
      { href: '/members', icon: 'shield-check', label: 'Anggota & Peran', desc: 'Undang anggota dan atur hak akses.', perm: ['members:view'] },
      { href: '/announcements', icon: 'megaphone', label: 'Pengumuman', desc: 'Pengumuman untuk karyawan.', perm: ['announcements:view'] },
      { href: '/settings/fields', icon: 'text-cursor-input', label: 'Field Karyawan', desc: 'Kolom tambahan data karyawan.', perm: ['employee_fields:create', 'employee_fields:edit', 'employee_fields:delete'] },
      { href: '/settings/ias', icon: 'plug', label: 'Integrasi IAS', desc: 'Kredensial IAS dan mapping akun jurnal.', perm: ['ias:view'], ias: true },
      { href: '/settings/api', icon: 'code-xml', label: 'REST API', desc: 'Kredensial aplikasi eksternal.', perm: ['api_clients:view'] }
    ]
  }
];

/** Menu yang boleh dilihat akun ini, tanpa kelompok yang kosong. */
export const visibleMenu = () => menu.map((g) => ({ ...g, items: g.items.filter((i) => (!i.owner || auth.canCreateCompany) && (!i.ias || auth.iasOn) && (!i.perm || i.perm.some((p) => auth.me?.permissions.includes(p)))) })).filter((g) => g.items.length);
