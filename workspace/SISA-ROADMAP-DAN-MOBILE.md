# Sisa Roadmap PRD & Evaluasi Mobile

> Per 2026-12-22. Sumber: `PRD-ERAYA-HR.md` §4 dan §7 dicocokkan dengan status di `AGENTS.md` dan kode. Fitur yang "belum ada" disimpulkan dari pencarian kode (grep), jadi masih bisa ada yang terlewat bila namanya berbeda.

## 1. Sisa roadmap PRD

Fase F0 sampai F4 dan semua fitur prioritas **M** sudah selesai, begitu juga hampir semua prioritas **S**.

### 1.1 Butuh pihak luar

| ID | Fitur | Prio | Penghambat |
|---|---|---|---|
| HR-ESS-07 | Notifikasi push FCM/APNs | M | Provider + kredensial. Data notifikasi in-app sudah siap. |
| HR-ATT-04 | Play Integrity / App Attest, anti-spoof pasif | S | Play Console + proyek Google Cloud |
| — | Webhook IAS nyata → HR | — | Domain dengan HTTPS publik. Jalur lokal sudah diuji. |

### 1.2 Prioritas S yang belum ada

| ID | Fitur | Catatan |
|---|---|---|
| HR-ATT-14 | Pengingat presensi (sebelum shift, pengingat pulang) | Bisa sekarang dengan notifikasi lokal, tanpa FCM |
| HR-ATT-01 | Retensi foto presensi (3 hari / 3 bulan / 2 tahun) | Belum ada job worker yang menghapus selfie lama |
| HR-PR-10 | Integrasi bank payroll / virtual account | Saat ini baru ekspor CSV/Excel |
| HR-PR-02 | Periode gaji mingguan / 2 mingguan | Ditunda; rencana di `rencana-periode-gaji-mingguan.md` |
| HR-PR-14 | Impor data payroll | Ekspor sudah ada, impor belum |
| HR-PR-07 | THR progresif karyawan baru | Tidak ditemukan di kode |
| HR-LV-04 | Kalender cuti tim + ulang tahun | Belum ada |
| HR-TT-03 | Komentar & lampiran tugas | Tugas sudah ada, komentar/lampiran belum |

### 1.3 Prioritas C

| ID | Fitur | Catatan |
|---|---|---|
| HR-EMP-10 | ID card karyawan (cetak/PDF/QR) | |
| HR-ATT-13 | Presensi via QR/NFC | |
| HR-ATT-16 | Menu mobile per peran/paket | |
| HR-ATT-22 | Lock notifikasi per perangkat | |
| HR-ORG-07 | Sosial media internal | |
| HR-EMP-13 | Cloud storage dokumen | |
| HR-EMP-07 | Integrasi job portal (rekrutmen) | Rekrutmen inti sudah ada |
| HR-PR-23 | Urutan komponen di slip gaji | Kolom `sort_order` sudah ada, tinggal UI |
| HR-ATT-12 | Tarik log langsung dari API mesin | Impor log mesin sudah ada |
| §4.10 | Pembatasan fitur per paket langganan | Belum ada sama sekali; penting untuk komersial |

## 2. Evaluasi mobile

Kondisi: sekitar 12 ribu baris Dart, 47 file, 6 berkas tes. Fitur besar sudah ada (wajah + liveness, presensi offline, live tracking, kunjungan klien, approval, ESS).

### 2.1 Yang bisa diperbaiki

| No | Temuan | Usulan | Ukuran | Status |
|---|---|---|---|---|
| 1 | Notifikasi hanya bisa dibuka lewat Akun → Notifikasi; tidak ada lonceng atau angka belum dibaca di Beranda | Lonceng + angka belum dibaca di header Beranda (dekat Inbox) | Kecil | Selesai 2026-12-22: lonceng + angka di header Beranda, dimuat ulang setelah kembali dari Notifikasi |
| 2 | Belum ada pengingat presensi (HR-ATT-14) | `flutter_local_notifications`, dijadwalkan dari jam shift yang dimuat di `today` | Sedang | Selesai 2026-12-22: `lib/core/attendance_reminder.dart`; `today.shift.work_days` ditambah di backend; sakelar di Akun |
| 3 | Dokumen & data keluarga (0050) belum ada di mobile; `documents_page.dart` baru menampilkan 1721-A1 | Endpoint `/me/documents`, `/me/family` + layar baca | Sedang | Selesai 2026-12-22: `/me/documents`, `/me/documents/{id}/content`, `/me/family` + `documents_page.dart` (Dokumen & keluarga) |
| 4 | Rekening bank belum tampil di Data pribadi (HR-ESS-06) | Tampilkan di `me/profile` | Kecil | Selesai 2026-12-22: `me/profile` sudah memuatnya; bagian Rekening gaji di Data pribadi |
| 5 | Daftar tugas saya belum ada di mobile (HR-TT-03) | Endpoint `/me/tasks` + layar daftar/ubah status | Sedang | Selesai 2026-12-22: `GET /me/tasks`, `PUT /me/tasks/{id}/status` + `tasks/tasks_page.dart` (Akun → Tugas saya) |
| 6 | Sisa cabang `SampleBadge` untuk nilai `'Contoh'` di `account_page.dart:396` | Hapus bila tidak ada baris yang memakainya | Kecil | Selesai 2026-12-22: cabang & kelas `SampleBadge` dihapus |
| 7 | Hanya 5 layar yang punya tarik-untuk-refresh (`RefreshIndicator`) | Samakan di semua layar daftar | Kecil | Selesai 2026-12-22: layar daftar lain ternyata sudah memakai `SubPage(onRefresh:)`; yang kurang hanya daftar Live tracking |
| 8 | `home_page.dart` (910 baris) dan `widgets.dart` (1.322 baris) terlalu besar | Pecah per bagian saat disentuh berikutnya | Belum mendesak | Belum |

### 2.2 Paket mobile cepat (tanpa migrasi)

Poin 1, 6, dan 7: lonceng dan angka belum dibaca di Beranda, bersih-bersih "Data contoh", dan tarik-untuk-refresh di semua layar daftar.
