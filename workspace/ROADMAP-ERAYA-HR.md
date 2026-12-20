# Roadmap Pengembangan — Eraya HR (HRIS, Absensi, Penggajian)

Dokumen ini adalah rencana pengembangan (roadmap) yang dapat dieksekusi untuk membangun Eraya HR. Sumber: `PRD-ERAYA-HR.md`. Setiap fase memiliki tujuan, keluaran, kriteria selesai, dan estimasi durasi. Urutan fase bersifat kaku (ketergantungan), tetapi tugas di dalam fase bisa dikerjakan paralel.

---

## 0. Prinsip umum

- Satu sumber kebenaran: Eraya HR untuk data karyawan/absensi/cuti/payroll; IAS untuk akuntansi & pajak.
- Stack mengikuti IAS: Go (chi, pgx/v5, goose, slog) · PostgreSQL 16 + RLS · Redis · SvelteKit SPA + Tailwind v4 + bits-ui + TanStack Query + zod · Flutter native untuk mobile.
- Setiap fase harus lolos kriteria selesai sebelum lanjut ke fase berikutnya.
- Tes otomatis (unit + integrasi) wajib hijau di setiap PR; migrasi DB wajib reversible (goose up/down).
- Secret (kunci API, webhook, enkripsi) tidak pernah di repo/chat/log.

---

## Fase F0 — Fondasi (estimasi: 3–4 minggu)

**Tujuan:** kerangka proyek siap, login berfungsi, tenant & RBAC berjalan, koneksi dasar ke IAS terbukti.

**Keluaran:**
- Repo backend (Go) + frontend (SvelteKit) + mobile (Flutter skeleton) terstruktur.
- Database PostgreSQL 16 dengan RLS per `company_id`; migrasi goose.
- Autentikasi: Eraya SSO (OIDC + PKCE) dan akun sendiri (email + password + MFA TOTP).
- Model multi-tenant: Organisasi → Perusahaan → Cabang/Unit/Departemen; keanggotaan & peran.
- RBAC: modul × aksi; peran bawaan (pemilik, admin HR, manajer, staf payroll, karyawan, auditor).
- Log aktivitas append-only.
- Integrasi IAS dasar: simpan kunci API, uji `GET /api/v1/company`, tanda tangan HMAC.
- CI: build + test + lint untuk backend & frontend.

**Kriteria selesai:**
- Dua perusahaan terisolasi (RLS terbukti dengan tes).
- Login SSO & lokal berfungsi di web dan mobile.
- Koneksi ke IAS berhasil (`GET /api/v1/company` mengembalikan profil).
- `goose up/down` berjalan tanpa error.

**Ketergantungan:** tidak ada (fase pertama).

---

## Fase F1 — HR inti + Gratis (estimasi: 5–7 minggu)

**Tujuan:** data karyawan, struktur organisasi, presensi native (GPS + selfie), shift, cuti, ESS dasar, time tracker dasar — setara paket Gratis.

**Keluaran:**
- Master karyawan (NIK, nama, foto, NPWP/NIK KTP, alamat, kontak, status PTKP, BPJS, status kepegawaian, kontrak).
- Impor data karyawan dari CSV/Excel dengan pratinjau galat per baris.
- Struktur organisasi pohon (departemen, unit, jabatan) + atasan langsung.
- Aplikasi native (Flutter) presensi masuk/pulang: GPS + geofence + selfie; validasi GPS/radius; tolak di luar radius.
- Shift & jadwal kerja per departemen/cabang; kalender kerja & hari libur.
- Aturan presensi: jam masuk/pulang, toleransi terlambat, denda, presensi pulang otomatis.
- Rekap kehadiran harian/bulanan.
- Koreksi presensi oleh HR/atasan dengan alasan + approval + audit.
- Cuti & izin: jenis cuti, kuota, pengajuan dari ESS, approval atasan, riwayat, saldo.
- ESS dasar di mobile: presensi, cuti/izin, jadwal, riwayat kehadiran, saldo cuti.
- Notifikasi pengingat presensi.
- Time tracker dasar (mulai/jeda/selesai, timesheet).
- Dasbor HR dasar (kehadiran hari ini, yang belum presensi, pengajuan menunggu).

**Kriteria selesai:**
- Karyawan bisa absen lewat aplikasi native & ajukan cuti.
- Rekap kehadiran benar (uji dengan data manual).
- Absensi di luar geofence ditolak; absensi offline ditandai "terlambat unggah" (jika diimplementasikan di F1; boleh ditunda ke F3).

**Ketergantungan:** F0.

---

## Fase F2 — Payroll (estimasi: 6–8 minggu)

**Tujuan:** penggajian otomatis dari absensi, PPh 21, slip gaji, kirim jurnal ke IAS — setara paket PRO.

**Keluaran:**
- Komponen gaji: pendapatan tetap (gaji pokok, tunjangan) & potongan (BPJS, PPh 21, kasbon, denda, koperasi); formula/besaran per karyawan atau grade.
- Periode gajian: bulanan (MVP); mingguan/2 minggu/per sekian hari (S).
- Hitung gaji otomatis dari absensi (hari kerja, alpa, terlambat, denda, lembur, cuti tidak berbayar).
- Pratinjau & finalisasi payroll (lock periode): draft → diperiksa → final; revisi via koreksi/balik.
- Lembur: pengajuan, persetujuan, perhitungan upah lembur (1,5×/2× sesuai UU).
- Kasbon karyawan: pengajuan, batas, cicilan potongan per bulan, sisa.
- THR otomatis berdasarkan masa kerja; THR progresif (opsional).
- PPh 21: TER bulanan (Jan–Nov) + perhitungan setahun Desember (Pasal 17, biaya jabatan 5% maks Rp6.000.000, PTKP, PKP dibulatkan ribuan); karyawan DTP; honorarium bukan pegawai; PPh 26. Tabel TER resmi PP 58/2023 (125 baris) dengan verifikasi.
- Slip gaji: nomor, rincian, take home pay, tampil di ESS, unduh PDF, layout dapat diatur.
- Bukti potong 1721-A1 tahunan (nomor `A1/<tahun>/<urut>`, cetak/PDF, CSV) (S).
- Kirim jurnal payroll ke IAS: `POST /api/v1/journals` (source=eraya_hr, ref=PAYROLL/...); status draf/terposting via webhook/polling; mapping akun (admin atur).
- Laporan payroll: ringkasan gaji, per departemen, rekap PPh 21, rekap lembur, rekap kasbon, biaya tenaga kerja per bulan.
- Ekspor data payroll (CSV/Excel).
- Reimbursement (S): pengajuan + bukti, kategori, approval, masuk payroll.
- Time tracker, klien & tugas (S): time tracker, manajemen klien/proyek, tugas dengan status/tenggat.

**Kriteria selesai:**
- Payroll final → jurnal draf muncul di IAS dengan angka seimbang (debit = kredit).
- Posting di IAS → webhook menandai status di HR.
- PPh 21 cocok dengan hitung manual / modul PPh 21 IAS (validasi silang).
- Slip gaji bisa diunduh PDF di ESS.

**Ketergantungan:** F1 (absensi & cuti dibutuhkan untuk hitung gaji).

---

## Fase F3 — BPJS & Elite (estimasi: 4–6 minggu)

**Tujuan:** BPJS, face recognition + liveness, absensi offline, approval bertingkat, laporan lengkap — setara paket Elite.

**Keluaran:**
- BPJS: Kesehatan (perusahaan 4% / karyawan 1%, batas atas upah) & Ketenagakerjaan (JHT 3,7%/2%, JP 2%/1% dengan batas atas, JKK, JKM, JKP bila berlaku); rekap iuran per program per karyawan; laporan iuran bulanan.
- 1721-A1 (jika belum di F2).
- Approval bertingkat (paket Elite): alur per jenis pengajuan/per departemen; delegasi saat atasan cuti.
- Face recognition 1:1 + liveness + device binding (HR-ATT-03/04): selfie + pencocokan wajah terhadap templat milik karyawan sendiri; tantangan gerak acak; tolak foto/layar; ikat 1 perangkat per karyawan.
- Absensi offline: data presensi disimpan terenkripsi di perangkat, diunggah otomatis saat online, ditandai "terlambat unggah", diverifikasi ulang di server.
- Integrasi mesin fingerprint/face reader (impor log) (S).
- Presensi via QR/NFC di lokasi (C).
- Validasi presensi via IP address (S).
- ID card karyawan (cetak/PDF/QR) (C).
- Laporan lengkap: rekap BPJS, rekap PPh 21 per masa, rekap kasbon, rekap reimbursement, biaya tenaga kerja per departemen/bulan, ekspor CSV/Excel & cetak PDF.
- Pengumuman perusahaan, kalender perusahaan, statistik karyawan (S).

**Kriteria selesai:**
- Rekap BPJS & PPh 21 cocok dengan hitung manual.
- A1 bisa diunduh.
- Presensi wajah lulus uji liveness (foto/layar ditolak).
- Absensi offline diuji (mata (airplane mode) → data terkirim saat online).

**Ketergantungan:** F2.

---

## Fase F4 — Champion (estimasi: 4–6 minggu)

**Tujuan:** fitur paket tertinggi: rekrutmen, KPI, petty cash, inventaris aset, live tracking, integrasi bank payroll — setara paket Champion.

**Keluaran:**
- Rekrutmen: lowongan, pelamar, tahapan seleksi, diterima → langsung jadi karyawan; integrasi job portal eksternal (C).
- KPI / penilaian kinerja periode.
- Petty cash karyawan (uang muka perjalanan, laporan pertanggungjawaban).
- Inventaris aset yang dipegang karyawan (laptop, kendaraan, dll).
- **Live Tracking (HR-ATT-11)** (S): sesi tracking, kirim titik lokasi periodik, peta real time, riwayat rute harian, jarak tempuh otomatis, blokir fake GPS, laporan durasi per lokasi, integrasi kunjungan klien & payroll (insentif). Detail: `rencana-live-tracking.md`.
- Integrasi bank payroll (ekspor daftar transfer / integrasi bank); payment connect virtual account (C).
- Multi NPWP pemotong, multi rekening bank pembayaran.
- Sosial media internal, cloud storage data karyawan (C).
- Custom menu aplikasi mobile (C).

- Impor & ekspor data presensi (S).

**Kriteria selesai:**
- Live tracking MVP: mulai/akhiri sesi + kirim titik + peta real time + riwayat rute + jarak tempuh berfungsi.
- Integrasi payroll: jarak tempuh/kunjungan masuk komponen insentif.
- Paket Champion siap rilis.

**Ketergantungan:** F3.

---

## Cross-cutting (berjalan di semua fase)

- **Testing:** unit test (backend & frontend), integrasi (DB RLS, API), e2e untuk alur kritis (presensi, payroll, jurnal IAS).
- **CI/CD:** build + test + lint di setiap PR; deploy staging otomatis; produksi lewat approval.
- **Keamanan:** secret di vault/env; enkripsi data sensitif (NPWP, NIK, BPJS, rekening); audit log; UU PDP.
- **i18n:** id (sumber), minimal en; ikuti pola IAS (kamus `src/lib/i18n`).
- **Performa:** rate limit API; cache Redis; indeks DB.
- **Dokumentasi:** tiap endpoint baru → apidocs; update PRD bila fitur berubah.
- **Observability:** slog (backend), error tracking, metrik dasar.

---

## Urutan ketergantungan (critical path)

```
F0 (fondasi) → F1 (HR inti + presensi + cuti) → F2 (payroll + PPh 21 + jurnal IAS)
                                                          → F3 (BPJS + face recog + offline)
                                                                → F4 (Champion + live tracking)
```

Fitur S/C (opsional) dapat ditunda tanpa memblokir fase berikutnya, kecuali yang menjadi ketergantungan (mis. absensi native untuk payroll).

---

## Estimasi total

| Fase | Durasi | Kumulatif |
|---|---|---|
| F0 | 3–4 minggu | 3–4 minggu |
| F1 | 5–7 minggu | 8–11 minggu |
| F2 | 6–8 minggu | 14–19 minggu |
| F3 | 4–6 minggu | 18–25 minggu |
| F4 | 4–6 minggu | 22–31 minggu |

Total MVP (F0–F2, paket PRO): ~14–19 minggu. Paket Elite (F3): ~18–25 minggu. Paket Champion (F4): ~22–31 minggu.

Estimasi ini asumsi tim kecil (2–4 developer). Sesuaikan dengan kapasitas tim.

---

## Risiko utama & mitigasi

| Risiko | Mitigasi |
|---|---|
| Tarif & aturan pajak/BPJS berubah | Tarif bertanggal berlaku, status `needs_review`, verifikasi ke konsultan/resmi. |
| PPh 21 Desember & THR | Uji dengan kasus hitung manual; validasi silang dengan modul PPh 21 IAS. |
| Batasan API IAS (jurnal selalu draf) | UI status draf/terposting/dibalik; akuntan memposting di IAS. |
| Baris jurnal luar belum punya pusat biaya | Akun beban per departemen atau kirim jurnal per departemen; usulkan penambahan field di IAS. |
| Webhook IAS wajib HTTPS & blokir IP privat | Endpoint HTTPS publik; dev gunakan polling. |
| Akurasi & penerimaan pengenalan wajah | Kalibrasi ambang dengan data nyata; fallback PIN/koreksi HR; uji liveness. |
| Data biometrik (UU PDP) | Persetujuan, enkripsi templat, batasi tujuan, retensi & hapus saat keluar. |
| Absensi online tidak selalu tersedia | Mode offline + tanda unggah; aturan penolakan saat data tidak valid. |
| Baterai HP (live tracking) | Optimasi interval pengiriman; foreground service. |
| Privasi live tracking | Tracking hanya saat sesi aktif; persetujuan karyawan; informasi tujuan. |

---

## Pertanyaan terbuka (perlu keputusan pemilik produk)

1. Batas waktu (Q): HR menggantikan modul payroll IAS atau berjalan berdampingan (opsi A vs B §5.4 PRD)?
2. Aplikasi mobile: Flutter (Android + iOS satu kode, rekomendasi) atau Kotlin (Android dulu)?
3. Perlu login satu akun Eraya (SSO) untuk karyawan juga, atau cukup undangan email + akun HR sendiri?
4. Siapa yang boleh memfinalisasi payroll (HR saja, atau HR + pemilik/approval)?
5. Apakah laporan per departemen di IAS wajib sejak F2 (menentukan apakah perlu ubah IAS untuk label pusat biaya)?
6. Bagaimana perlakuan karyawan yang juga tercatat di master payroll IAS lama (migrasi)?

---

*Disusun dari PRD-ERAYA-HR.md. Perbarui dokumen ini bila scope atau prioritas berubah.*
