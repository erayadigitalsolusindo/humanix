# PRD — Eraya HR (HRIS, Absensi, dan Penggajian Terintegrasi Intelligent Accounting System)

| | |
|---|---|
| Versi | 0.2 (draf perencanaan — revisi mobile native & pengenalan wajah) |
| Tanggal | 2026-12-19 |
| Lokasi dokumen | `D:\Coding\apps\eraya_hr\workspace\PRD-ERAYA-HR.md` |
| Calon repo | `D:\Coding\apps\eraya_hr` |
| Sistem terkait | **Intelligent Accounting System / IAS** (`D:\Coding\apps\eraya_accounting`, domain `accounting.erayadigital.co.id`) |
| Pembanding | [Gajihub](https://gajihub.com/) — HR, absensi, dan payroll dalam satu platform |
| Stack acuan | Mengikuti IAS: Go (chi, pgx/v5, goose, slog) · PostgreSQL 16 + RLS · Redis · SvelteKit SPA + Tailwind v4 + bits-ui + TanStack Query + zod · UI Dreams Core |
| Aplikasi mobile | **Native Android & iOS** — **Flutter** (rekomendasi; satu basis kode) atau **Kotlin** (Android dulu). Presensi wajah, GPS, offline, notifikasi native (§6.4–6.5) |

> Dokumen ini adalah hasil pembelajaran atas project IAS dan riset fitur Gajihub. Isinya: ringkasan IAS, fitur Gajihub, rancangan fitur Eraya HR, dan **cara koneksi ke IAS** (SSO, API publik, webhook, sinkronisasi jurnal payroll).

---

## 1. Ringkasan

Eraya HR adalah aplikasi cloud untuk mengelola **data karyawan (HR), absensi, cuti/izin, dan penggajian (payroll)** dalam satu platform, dengan aplikasi mandiri untuk karyawan (Employee Self Service/ESS). Aplikasi ini terhubung ke **IAS (Intelligent Accounting System)** supaya data karyawan dan hasil payroll langsung menjadi **jurnal akuntansi dan dokumen pajak** (PPh 21, BPJS, 1721-A1) tanpa input ulang.

Pembagian tanggung jawab yang disarankan:

| Area | Pemilik data (source of truth) | Catatan |
|---|---|---|
| Data karyawan, kontrak, jabatan, jadwal, absensi, cuti, lembur, kasbon, reimbursement | **Eraya HR** | Dipakai untuk hitung payroll |
| Komponen gaji, perhitungan gaji, PPh 21, BPJS, THR, slip gaji | **Eraya HR** (disarankan) | IAS hanya menyediakan modul PPh 21 sederhana (lihat §2.6) |
| Buku besar, jurnal, laporan keuangan, dokumen pajak perusahaan | **IAS** | HR mengirim ringkasan jurnal payroll ke IAS |
| Pajak penjualan/pembelian, faktur pajak, Coretax, aset | **IAS** | Tidak disentuh HR |
| Identitas pengguna (login) | **Eraya SSO** atau akun masing-masing aplikasi | Bisa terhubung lewat email terverifikasi |

Prinsip: **data cukup diinput sekali**. Absensi → lembur/keterlambatan → payroll → jurnal IAS → laporan keuangan.

---

## 2. Hasil pembelajaran project IAS (Intelligent Accounting System)

### 2.1 Identitas dan posisi produk
- Nama produk: **Intelligent Accounting System** (IAS), software akuntansi & pajak online untuk UKM Indonesia.
- Domain: `accounting.erayadigital.co.id`. Repo: `D:\Coding\apps\eraya_accounting`.
- Prefiks branding teknis: `siak` (namespace Go `siak/internal/...`, cookie `siak_rt`, header `X-Siak-*`, prefix key `sk_`/`ss_`).
- Produk berdiri sendiri. Integrasi ke sistem lain hanya lewat **API terbuka** dan **webhook**.

### 2.2 Stack dan arsitektur
| Lapisan | Teknologi |
|---|---|
| Backend | Go — chi (router), pgx/v5 (PostgreSQL), goose (migrasi), slog (log) |
| Database | PostgreSQL 16 + **Row Level Security per `company_id`** |
| Cache/rate limit | Redis |
| Frontend | SvelteKit SPA (`adapter-static`), TanStack Query, Tailwind v4, bits-ui, zod |
| Desktop | Tauri (`source/web/src-tauri`) |
| i18n | id (sumber), en, ja, ko, zh — semua teks UI lewat kamus `src/lib/i18n` |
| Port dev | Web 5203, API 8083, PostgreSQL 5440, Redis 6390, Mailpit SMTP 1027/UI 8027, SSO Eraya 5202/8082 |

### 2.3 Model data inti
```
Akun (identitas login) 1─* Keanggotaan *─1 Organisasi (pemegang langganan) 1─* Perusahaan (satu set buku akuntansi)
                                                                                 └─ Cabang, Gudang, Pusat biaya/laba
```
- **Akun** = orang (login Eraya SSO atau akun SIAK sendiri).
- **Organisasi** = pemegang langganan dan tagihan.
- **Perusahaan** = satu set buku terpisah. Semua tabel akuntansi ber-`company_id` + RLS.
- Satu orang bisa tergabung ke banyak perusahaan dengan peran berbeda (konsultan).
- Perusahaan aktif disimpan di token (`cid`), diganti lewat `/api/session/company`.
- Mata uang fungsional selalu IDR; transaksi valas disimpan dalam IDR + kurs.

### 2.4 Autentikasi
- Dua jalur login:
  1. **Eraya SSO** — OIDC Authorization Code + PKCE S256; token RS256 via JWKS; endpoint `/oauth/authorize|token|userinfo|revoke|logout`; MFA TOTP/OTP email; klien didaftarkan di `/apps` atau admin.
  2. **Akun SIAK sendiri** — email + password, verifikasi email, reset password, MFA TOTP.
- Identitas SSO disimpan sebagai pasangan `(issuer, sub)` di `account_identities`.
- Penautan akun SSO ↔ akun lokal memakai **email terverifikasi yang sama**.
- Sesi: access token pendek + refresh cookie `httpOnly` (`siak_rt`, Path `/api/auth`).
- Env SSO di IAS: `SSO_ISSUER`, `SSO_CLIENT_ID`, `SSO_CLIENT_SECRET`, `SSO_REDIRECT_URI` (contoh `http://localhost:5203/auth/eraya/callback`).
- Env wajib: `SECRET_KEY` (32 byte base64; dipakai untuk token akses, enkripsi TOTP, dan **enkripsi secret API key/webhook**).

### 2.5 Hak akses (RBAC)
- Modul × aksi: modul `company`, `members`, `audit`, `coa`, `journal`, `banking`, `sales`, `purchase`, `reports`, `settings`; aksi `view`, `create`, `edit`, `delete`, `approve`.
- Ada izin per submenu (contoh `sales.invoices`, `purchase.payroll`, `settings.api`).
- Peran bawaan antara lain: pemilik, admin, akuntan, staf, pembaca.
- Pengaturan API key & webhook berada di submenu **`settings.api`** (izin `settings.api`: view/create/edit/delete/approve).
- Pemilik selalu boleh mengakses dari semua perangkat (desktop, web, HP); anggota lain bisa dibatasi lewat kolom "Boleh masuk dari".

### 2.6 Modul payroll yang SUDAH ada di IAS
IAS punya modul payroll **sederhana** untuk PPh 21, bukan HRIS penuh:
- **Master karyawan pajak** (`/api/payroll/employees`): kode, nama, NPWP atau NIK 16 digit, status PTKP, tanda DTP, aktif.
- **Tabel TER** (`/api/payroll/ter`): impor 125 baris resmi PP 58/2023 (kategori A/B/C), verifikasi terhadap templat, unduh templat, status.
- **Hitung PPh 21 Januari–November** (`/api/payroll/runs`): isi bruto bulanan per karyawan → PPh 21 = bruto × tarif TER; karyawan DTP dihitung 0.
- **Desember setahun**: PPh setahun Pasal 17 − PPh Jan–Nov; biaya jabatan 5% maks Rp6.000.000; PTKP; PKP dibulatkan ke bawah ribuan.
- **Honorarium bukan pegawai**, pekerja harian, dan **PPh 26**.
- **Jurnal gaji**: pengaturan tiga akun (beban gaji, utang PPh 21/26, kas/bank); setiap perhitungan membuat **jurnal draf**; jurnal yang sudah diposting mengunci simpan ulang (`PAYROLL_JOURNAL_POSTED`).
- **Bukti potong 1721-A1**: terbit per tahun, nomor `A1/<tahun>/<urut>`, cetak/PDF, unduh CSV; slip yang ada mengunci perhitungan tahun itu (`PAYROLL_A1_ISSUED`).
- **Laporan**: rekap gaji & PPh 21 (`/reports/payroll`), honorarium & PPh 26 (`/reports/honorarium`).
- **Belum ada** di IAS: tunjangan/potongan rinci, BPJS Kesehatan & Ketenagakerjaan, lembur, absensi, cuti, kasbon, slip gaji, THR, periode gajian mingguan. Ini yang akan diisi Eraya HR.

### 2.7 API publik IAS (`/api/v1`)
Dokumentasi interaktif ada di halaman aplikasi **Pengaturan → API → Referensi API** (`/settings/api`); berkas hasil generator: `source/web/src/lib/apidocs.gen.json` (dibuat ulang dengan `go run ./cmd/apidocs`).

**Autentikasi API key + HMAC** (bukan login pengguna):
- Kunci dibuat di **Pengaturan → API** (`POST /api/settings/api-keys`), maksimal **20 kunci aktif per perusahaan**; secret hanya ditampilkan sekali.
- Bentuk kunci: `key_id` berawalan `sk_`, `secret` berawalan `ss_`. Secret disimpan terenkripsi (`secret_sealed`) di DB.
- Setiap permintaan wajib memakai header:
  ```
  X-Siak-Key:        <key_id>
  X-Siak-Timestamp:  <detik unix sekarang>
  X-Siak-Signature:  <hex HMAC-SHA256>
  ```
- Tanda tangan:
  ```
  string_to_sign = ts + "\n" + METHOD + "\n" + RequestURI + "\n" + sha256hex(body)
  signature      = hex( HMAC-SHA256(secret, string_to_sign) )
  ```
  `RequestURI` = path + query persis seperti dikirim (mis. `/api/v1/journals?x=1`). Toleransi jam **±5 menit**.
- Whitelist IP (opsional, maks 20 entri IP/CIDR). Kosong = semua IP. Gagal IP → `403 ip_not_allowed`.
- Batas laju per kunci: default **120 permintaan/menit**, bisa diatur 1–6000. Lewat batas → `429 rate_limited` + header `Retry-After: 60`.
- Scope (kasar, dicek di middleware): `journal:write`, `journal:read`, `master:read`, `sales:read`, `sales:write`, `purchase:read`, `banking:read`, `reports:read`.
- Semua kegagalan identitas (key salah, tanda tangan salah, timestamp basi) memberi `401 {"error":"invalid_credentials"}`.

**Endpoint `/api/v1` yang tersedia saat ini**:
| Method | Path | Scope | Keterangan |
|---|---|---|---|
| GET | `/api/v1/company` | `master:read` | Profil perusahaan |
| GET | `/api/v1/accounts` | `master:read` | Bagan akun (COA) |
| GET | `/api/v1/items` | `master:read` | Barang/jasa |
| GET | `/api/v1/partners` | `sales:read` | Pelanggan/pemasok |
| POST | `/api/v1/partners` | `sales:write` | Buat mitra (idempoten) |
| GET | `/api/v1/invoices`, `/api/v1/invoices/{id}` | `sales:read` | Faktur penjualan |
| POST | `/api/v1/invoices` | `sales:write` | Buat faktur (idempoten) |
| GET | `/api/v1/receipts` | `sales:read` | Penerimaan pembayaran |
| POST | `/api/v1/receipts` | `sales:write` | Buat penerimaan (idempoten) |
| GET | `/api/v1/quotes` | `sales:read` | Penawaran |
| GET | `/api/v1/journals` | `journal:read` | Daftar jurnal |
| GET | `/api/v1/purchase/orders` | `purchase:read` | Pesanan pembelian |
| GET | `/api/v1/purchase/bills` | `purchase:read` | Tagihan pembelian |
| GET | `/api/v1/banking/accounts` | `banking:read` | Akun kas/bank |
| GET | `/api/v1/reports/trial-balance` | `reports:read` | Neraca saldo |
| POST | `/api/v1/journals` | `journal:write` | **Kirim jurnal dari sumber luar** |
| GET | `/api/v1/journals/{source}/{ref}` | `journal:read` | Status jurnal kiriman luar |
| PUT | `/api/v1/journals/{source}/{ref}` | `journal:write` | Ganti isi **draf** kiriman luar |
| DELETE | `/api/v1/journals/{source}/{ref}` | `journal:write` | Hapus **draf** kiriman luar |

**Jurnal dari sumber luar** (pintu utama integrasi payroll):
- Idempoten per pasangan `(source, ref)`. `source` cocok `^[a-z0-9._-]{1,40}$`; `ref` maks 100 karakter.
- Selalu masuk sebagai **draf** (tidak langsung posted). Akuntan memeriksa lalu memposting di IAS.
- Akun ditunjuk dengan **kode akun** (`account_code`), bukan UUID.
- Bentuk data:
  ```json
  {
    "source": "eraya_hr",
    "ref": "PAYROLL/2026-12/RUN-001",
    "date": "2026-12-25",
    "memo": "Gaji Desember 2026",
    "lines": [
      { "account_code": "6101", "debit": "50000000.00", "credit": "0", "memo": "Beban gaji" },
      { "account_code": "2108", "debit": "0", "credit": "3500000.00", "memo": "Utang PPh 21" },
      { "account_code": "2109", "debit": "0", "credit": "2000000.00", "memo": "Utang BPJS" },
      { "account_code": "1101", "debit": "0", "credit": "44500000.00", "memo": "Bank -- gaji bersih" }
    ]
  }
  ```
- Uang dikirim sebagai string desimal 2 angka (`"50000000.00"`) atau angka; maksimal 2 desimal. Total debit harus sama dengan total kredit, minimal 2 baris.
- Kirim ulang `(source, ref)` yang sama tidak membuat jurnal baru: respons `200` dengan jurnal lama (kiriman pertama `201`).
- Ubah/hapus hanya saat status masih **draf**. Setelah diposting, koreksi lewat **jurnal balik** di IAS.
- **Batasan**: baris jurnal luar saat ini hanya `account_code`, `debit`, `credit`, `memo` — belum ada label pusat biaya/pusat laba dan belum ada departemen.

### 2.8 Webhook keluar IAS
- Didaftarkan di **Pengaturan → API → Webhook** (`/api/settings/webhooks`), maksimal **10 endpoint per perusahaan**.
- URL wajib **HTTPS**. Pengiriman menolak alamat loopback/privat/link-local/multicast (perlindungan SSRF). **Untuk dev lokal, webhook IAS tidak bisa menembak `localhost`** — perlu tunnel HTTPS publik atau uji lewat test/manual di aplikasi.
- Header yang dikirim:
  ```
  X-Siak-Event:     <nama event, mis. journal.posted>
  X-Siak-Delivery:  <uuid pengiriman>
  X-Siak-Signature: t=<unix> , v1=<hex HMAC-SHA256(secret, t + "." + body)>
  ```
  Format persis `t=<ts>,v1=<sig>` tanpa spasi.
- Payload JSON berisi `event` dan `detail` (`detail.id`, `detail.ref`, `detail.source` untuk jurnal kiriman luar; `detail.reverses*` untuk jurnal balik).
- Antrean dibuat di transaksi yang sama dengan perubahan data (outbox). Worker mengirim tiap ±5 detik.
- Percobaan ulang bila gagal: 1 menit → 5 menit → 30 menit → 2 jam → 6 jam, lalu status `failed`. Log pengiriman di `/api/settings/webhook-deliveries`.
- Event yang relevan untuk Eraya HR (daftar lengkap dari `activity.webhookEvents`):
  - Jurnal: `journal.created`, `journal.updated`, `journal.deleted`, `journal.posted`, `journal.reversed`
  - Payroll IAS: `payroll.processed`
  - Periode: `period.closed`, `period.reopened`
  - Lain-lain: `invoice.created`, `payment.received`, `bill.created`, `expense.created`, `tax_invoice.issued`, `withholding.created`, `account.created/updated/deleted`, dll.
  - Uji: `ping`.
- Respons 2xx = terkirim. Selain itu dianggap gagal dan dijadwalkan ulang.

### 2.9 Konvensi penting yang sebaiknya ditiru Eraya HR
- `company_id` dan user selalu dari token di server, bukan dari body request.
- Akses tenant hanya lewat helper transaksi yang memeriksa keanggotaan + izin.
- Uang `NUMERIC(18,2)`, kuantitas `NUMERIC(18,3)`, tidak pernah float.
- Satu use-case = satu transaksi DB; efek samping (email, webhook) setelah commit.
- Idempotensi dokumen (`Idempotency-Key` + UNIQUE nomor dokumen).
- Log aktivitas append-only di transaksi yang sama; jurnal posted immutable.
- Tabel bertenant: `company_id uuid NOT NULL`, `ENABLE ROW LEVEL SECURITY`, policy `company_id = NULLIF(current_setting('app.company_id', true), '')::uuid`.
- Aplikasi konek sebagai role non-owner (`siak_app`); migrasi sebagai owner (`DATABASE_OWNER_URL`).
- Secret tidak di repo/chat/log.

---

## 3. Riset pembanding: fitur Gajihub

### 3.1 Modul utama Gajihub
| Modul | Isi |
|---|---|
| **Data karyawan (HRIS)** | Database karyawan terpusat, struktur organisasi/hierarki jabatan, riwayat jabatan & mutasi (manajemen karir), dokumen karyawan, ID card, inventaris aset, rekrutmen (lowongan → lamaran → seleksi → data karyawan), KPI. |
| **Absensi** | Aplikasi Android & iOS, presensi via smartphone, **validasi GPS / radius lokasi**, selfie + **face recognition**, **abuse detection** (tolak fake GPS, fake IP, wajah tidak cocok), **liveness detection** (deteksi gerakan wajah), **live tracking GPS**, absensi **offline**, presensi keluar otomatis, integrasi fingerprint, penjadwalan shift, rekap kehadiran, analitik kehadiran. |
| **Jadwal & pola kerja** | Shift kerja (mis. pagi 07:00–15:00), jadwal per karyawan/cabang, aturan jam kerja, hari libur/kalender libur perusahaan, batas jam maksimal, aturan penyimpangan presensi. |
| **Cuti & izin** | Pengajuan cuti/izin dari HP (ESS), kuota cuti tahunan, cuti bersama, approval atasan, riwayat cuti. |
| **Lembur & keterlambatan** | Pengajuan lembur, perhitungan upah lembur otomatis masuk slip gaji, denda keterlambatan otomatis, presensi keluar otomatis. |
| **Payroll** | Hitung gaji otomatis dari absensi, komponen tunjangan & potongan, formula dinamis, **lembur & THR otomatis**, **THR progresif**, **PPh 21 & PPh 26 otomatis**, **BPJS Kesehatan & BPJS Ketenagakerjaan otomatis** (potongan masuk slip & laporan iuran), **kasbon karyawan**, **reimbursement**, **petty cash**, slip gaji real-time di mobile, pengaturan layout slip gaji, periode gajian bulanan/mingguan/2 minggu/per sekian hari, integrasi bank payroll (1 atau lebih rekening), histori payroll, laporan payroll & PPh 21. |
| **ESS (Employee Self Service)** | Aplikasi mobile karyawan: absen, ajukan cuti/izin, ajukan lembur, kunjungan klien, reimbursement, lihat slip gaji. |
| **Approval** | Approval presensi, cuti, izin, lembur, reimbursement; **approval bertingkat** (paket Elite). |
| **Time tracker & tugas** | Time tracker, manajemen klien, pembagian & pemantauan tugas (PRO). |
| **Laporan & analitik** | ±30 laporan HR & performa (kehadiran, kompensasi, demografi, produktivitas, ringkasan gaji: gaji pokok, total tunjangan, total potongan, take home pay; PPh 21; BPJS; kasbon; reimbursement). |
| **Integrasi** | Integrasi software akuntansi (Kledo), integrasi absensi & HRIS ↔ payroll. |

### 3.2 Paket dan harga Gajihub (dibaca dari gajihub.com, Des 2026)
| Paket | Harga | Fitur khas |
|---|---|---|
| **Gratis** | Rp 0, unlimited karyawan | Absensi Android/iOS, validasi GPS, manajemen karyawan, ESS, cuti & izin, time tracker |
| **PRO** | Rp 6.900 /bulan/karyawan | Payroll, lembur & THR otomatis, jadwal & shift, kasbon, manajemen karir/klien/tugas, layout slip gaji, absensi offline, integrasi akuntansi, time tracker |
| **Elite** | Rp 14.900 /bulan/karyawan | PPh 21 & BPJS otomatis, approval bertingkat, reimbursement, face recognition, live tracking GPS, ID card, THR progresif, statistik payroll & HRIS |
| **Champion** | Rp 19.900 /bulan/karyawan | KPI, rekrutmen, petty cash, liveness detection, inventaris aset |

Pelajaran untuk Eraya HR: **absensi gratis tanpa batas karyawan** sebagai pintu masuk; **payroll dan pajak** sebagai fitur berbayar; **integrasi akuntansi** sebagai pembeda utama (di sini Eraya HR punya keunggulan alami karena terhubung langsung ke IAS).

### 3.3 Cek kelengkapan fitur Gajihub → Eraya HR

Kesimpulan: **semua modul dan fitur Gajihub sudah dipetakan** ke ID fitur Eraya HR di §4 (paritas fungsional; pengerjaannya bertahap sesuai roadmap §7). Dua fitur yang tadinya hanya disebut di tabel riset — **time tracker** serta **manajemen klien & tugas** — sudah diberi ID sendiri di §4.6. Fitur detail lanjutan (validasi IP, custom menu mobile, retensi foto, multi lokasi kantor, impor/ekspor presensi & payroll, statistik karyawan, pengumuman, kalender, cloud storage, dll.) diberi ID tambahan di §4.11. Live tracking GPS (HR-ATT-11) ditingkatkan ke prioritas S dengan rincian kemampuan GajiHub-style.

| Modul Gajihub | Fitur Gajihub | ID di Eraya HR |
|---|---|---|
| HRIS | Database karyawan, struktur organisasi, dokumen, data keluarga, impor | HR-ORG-04, HR-EMP-01..05, HR-EMP-11 |
| HRIS | Manajemen karir/mutasi, ID card, inventaris aset, rekrutmen, KPI | HR-EMP-06, HR-EMP-07, HR-EMP-08, HR-EMP-09, HR-EMP-10 |
| Absensi | Aplikasi Android & iOS, presensi smartphone | HR-ATT-01, HR-ESS-08, §6.4 |
| Absensi | Validasi GPS/radius, live tracking GPS | HR-ATT-02, HR-ATT-11 |
| Absensi | Face recognition, liveness detection, abuse detection | HR-ATT-03, HR-ATT-04, §6.5 |
| Absensi | Absensi offline, presensi keluar otomatis, fingerprint, QR/NFC | HR-ATT-05, HR-ATT-07, HR-ATT-12, HR-ATT-13 |
| Absensi | Shift & jadwal, kalender libur, rekap & analitik kehadiran | HR-ATT-06, HR-ATT-07, HR-ATT-08, §4.9 |
| Cuti & izin | Pengajuan dari HP, kuota, cuti bersama, approval, riwayat | HR-LV-01..05, §4.8 |
| Lembur & keterlambatan | Pengajuan, upah lembur otomatis, denda keterlambatan | HR-ATT-10, HR-PR-03 |
| Payroll | Komponen gaji, formula, lembur & THR otomatis, THR progresif | HR-PR-01, HR-PR-02, HR-PR-03, HR-PR-07 |
| Payroll | PPh 21 & PPh 26, BPJS Kesehatan & Ketenagakerjaan | HR-PR-05, HR-PR-06 |
| Payroll | Kasbon, reimbursement, petty cash | HR-LV-06, HR-LV-07, HR-LV-08, HR-PR-09 |
| Payroll | Slip gaji real-time di mobile & layout slip | HR-PR-08, HR-ESS-04 |
| Payroll | Periode gajian, integrasi bank, histori, laporan | HR-PR-02, HR-PR-10, HR-PR-12, HR-PR-13, HR-PR-14 |
| ESS | Absen, cuti/izin, lembur, kunjungan klien, reimbursement, slip | HR-ESS-01..05, HR-ESS-06..08 |
| Approval | Approval presensi/cuti/izin/lembur/reimbursement, bertingkat | HR-ATT-09, §4.8 |
| Time tracker & tugas | Time tracker, manajemen klien, pembagian & pemantauan tugas | HR-TT-01, HR-TT-02, HR-TT-03 |
| Laporan & analitik | ±30 laporan HR, payroll, PPh 21, BPJS, kasbon, reimbursement | §4.9 (daftar laporan disesuaikan) |
| Integrasi | Integrasi software akuntansi (Kledo) | §5 (ke IAS, lebih dalam: SSO + API + webhook) |
| Fitur detail | Validasi IP, custom menu mobile, retensi foto, multi lokasi kantor, impor/ekspor presensi & payroll, statistik karyawan, pengumuman, kalender, cloud storage, dll. | §4.11 |

Catatan: paritas **fitur** ya; nama, logo, dan aset Gajihub tidak boleh disalin. Yang ditiru adalah kemampuan produknya.

---

## 4. Rancangan fitur Eraya HR

Prioritas: **M** = wajib MVP, **S** = seharusnya, **C** = boleh nanti.

### 4.1 Organisasi & pengguna
| ID | Fitur | Prio |
|---|---|---|
| HR-ORG-01 | Model multi-tenant: Organisasi (pemegang langganan) → Perusahaan → Cabang/Unit/Departemen. Mendukung satu organisasi dengan banyak perusahaan (konsultan), seperti IAS. | M |
| HR-ORG-02 | Login Eraya SSO (OIDC + PKCE) dan akun sendiri (email + password, verifikasi email, MFA TOTP). Penautan lewat email terverifikasi. | M |
| HR-ORG-03 | Peran & hak akses: pemilik, admin HR, manajer/persetuju, staf payroll, karyawan (ESS), auditor (baca saja). Izin per modul × aksi. | M |
| HR-ORG-04 | Struktur organisasi pohon (departemen, unit, jabatan) + atasan langsung; menjadi dasar alur approval. | M |
| HR-ORG-05 | Undang pengguna lewat email; satu akun bisa di beberapa perusahaan. | M |
| HR-ORG-06 | Log aktivitas append-only. | M |

### 4.2 Data karyawan (HRIS)
| ID | Fitur | Prio |
|---|---|---|
| HR-EMP-01 | Master karyawan: NIK internal, nama, foto, tempat/tanggal lahir, NPWP, NIK KTP (16 digit), alamat, kontak, email, status kawin, jumlah tanggungan, **status PTKP**, status DTP, agama/golongan darah (opsional), nomor BPJS Kesehatan & BPJS Ketenagakerjaan. | M |
| HR-EMP-02 | Status kepegawaian: tetap, kontrak, magang, harian lepas, outsourcing; aktif/nonaktif/cuti panjang; tanggal masuk & keluar. | M |
| HR-EMP-03 | Kontrak kerja: riwayat kontrak, jenis, tanggal mulai/akhir, jabatan, gaji pokok, lampiran PDF, pengingat kontrak berakhir. | M |
| HR-EMP-04 | Dokumen karyawan: KTP, NPWP, ijazah, kontrak, sertifikat; unggah, kedaluwarsa, izin akses. | S |
| HR-EMP-05 | Data keluarga & tanggungan (untuk PTKP dan BPJS). | S |
| HR-EMP-06 | Riwayat jabatan, mutasi, promosi, penilaian (manajemen karir). | S |
| HR-EMP-07 | Rekrutmen: lowongan, pelamar, tahapan seleksi, diterima → langsung jadi karyawan. Termasuk integrasi job portal eksternal (HR-EMP-14 digabung). | C |
| HR-EMP-08 | KPI / penilaian kinerja periode. | C |
| HR-EMP-09 | Inventaris aset yang dipegang karyawan (laptop, kendaraan, dll). | C |
| HR-EMP-10 | ID card karyawan (cetak/PDF/QR). | C |
| HR-EMP-11 | Impor & ekspor data karyawan dari CSV/Excel dengan pratinjau galat per baris (HR-EMP-12 digabung). | M |

### 4.3 Absensi
| ID | Fitur | Prio |
|---|---|---|
| HR-ATT-01 | Presensi masuk/pulang lewat **aplikasi native Android & iOS** (Flutter, §6.4), bukan PWA. Aplikasi memakai kamera, GPS, sensor gerak, dan notifikasi lokal. Retensi foto presensi 3 hari/3 bulan/2 tahun sesuai paket (HR-ATT-23 digabung). | M |
| HR-ATT-02 | Validasi lokasi GPS + geofence per kantor/cabang (radius meter, peta titik); tolak di luar radius sesuai kebijakan. Multi lokasi kantor/cabang dengan batas jumlah sesuai paket (HR-ATT-24 digabung). | M |
| HR-ATT-03 | Selfie + **pencocokan wajah 1:1** terhadap templat milik karyawan sendiri (face recognition, §6.5), bukan pencarian bebas 1:N. Opsional per kebijakan; aktif di paket Elite. | M/S |
| HR-ATT-04 | Deteksi kecurangan: tolak mock location/fake GPS, cek keaslian aplikasi (Play Integrity/App Attest), ikat 1 perangkat per karyawan, dan **liveness** (tantangan gerak acak: kedip, senyum, toleh) plus deteksi foto/layar palsu. Termasuk validasi presensi advance (radius, waktu, perangkat) (HR-ATT-18 digabung). | S |
| HR-ATT-05 | Absensi offline: data presensi disimpan terenkripsi di perangkat, diunggah otomatis saat online, diberi tanda "terlambat unggah" dan diverifikasi ulang di server. | S |
| HR-ATT-06 | Jadwal & shift: pola kerja per departemen/cabang, rotasi shift, kalender kerja, hari libur & cuti bersama. Termasuk kalender perusahaan (HR-ORG-08 digabung). | M |
| HR-ATT-07 | Aturan presensi: jam masuk/pulang, toleransi terlambat, denda keterlambatan, presensi pulang otomatis, batas jam kerja. | M |
| HR-ATT-08 | Rekap kehadiran harian/bulanan: hadir, terlambat, izin, cuti, sakit, alpa, lembur, jam kerja efektif. | M |
| HR-ATT-09 | Koreksi presensi oleh HR/atasan dengan alasan + approval + jejak audit. | M |
| HR-ATT-10 | Lembur: pengajuan sebelum/sesudah, persetujuan, perhitungan upah lembur sesuai aturan (mis. 1,5× jam pertama, 2× jam berikutnya; hari libur sesuai UU Ketenagakerjaan — verifikasi ke aturan resmi). | M |
| HR-ATT-11 | **Live tracking GPS** (perjalanan dinas/kunjungan klien): pantau posisi & aktivitas karyawan lapangan secara real time berbasis GPS; riwayat rute harian; jarak tempuh otomatis; blokir fake GPS; laporan durasi per lokasi; integrasi ke payroll (insentif/jarak tempuh). Cocok untuk sales, driver, canvasser, teknisi. | S |
| HR-ATT-12 | Integrasi mesin fingerprint/face reader (impor log mesin, atau API perangkat). | S/C |
| HR-ATT-13 | Presensi via QR/NFC di lokasi. | C |
| HR-ATT-14 | Pengingat presensi (notifikasi sebelum shift, pengingat pulang). | S |

### 4.4 Cuti, izin, dan reimbursement
| ID | Fitur | Prio |
|---|---|---|
| HR-LV-01 | Jenis cuti: tahunan, sakit, melahirkan, ayah, duka, menikah, cuti bersama, izin khusus; aturan berbayar/tidak. | M |
| HR-LV-02 | Kuota cuti per karyawan per tahun, sisa kuota, carry-over, penyesuaian manual oleh HR. | M |
| HR-LV-03 | Pengajuan dari ESS (tanggal, durasi, alasan, lampiran) + alur approval (atasan → HR; bertingkat). | M |
| HR-LV-04 | Saldo & riwayat cuti; kalender cuti tim. Termasuk pengaturan timeline izin, cuti, dan ulang tahun (HR-ATT-21/HR-LV-09 digabung). | M |
| HR-LV-05 | Izin setengah hari / terlambat / pulang cepat. | S |
| HR-LV-06 | Reimbursement: pengajuan + bukti, kategori, approval, masuk ke payroll (tambahan penghasilan) atau kas. | S |
| HR-LV-07 | Kasbon karyawan: pengajuan, batas maksimal, approval, cicilan potongan per bulan ke slip gaji, sisa kasbon. | S |
| HR-LV-08 | Petty cash karyawan (uang muka perjalanan, laporan pertanggungjawaban). | C |

### 4.5 Payroll
| ID | Fitur | Prio |
|---|---|---|
| HR-PR-01 | Komponen gaji: pendapatan tetap (gaji pokok, tunjangan jabatan, tunjangan makan, transport, komunikasi, tunjangan keluarga) dan potongan (BPJS, PPh 21, kasbon, denda, koperasi). Formula/besaran per karyawan atau per grade. | M |
| HR-PR-02 | Periode gajian: bulanan (M); mingguan/2 minggu/per sekian hari (S). | M/S |
| HR-PR-03 | Hitung gaji otomatis dari absensi: hari kerja, alpa, terlambat, denda, lembur, cuti tidak berbayar. Termasuk hitung prorata gaji otomatis (HR-PR-20) dan setting lembur advance (HR-PR-22). | M |
| HR-PR-04 | Pratinjau dan finalisasi payroll (lock periode): draft → diperiksa → final. Revisi setelah final lewat payroll koreksi/balik. Termasuk penyesuaian gaji advance (HR-PR-24 digabung). | M |
| HR-PR-05 | **PPh 21**: metode TER bulanan (Jan–Nov) dan perhitungan setahun Desember (Pasal 17, biaya jabatan 5% maks Rp6.000.000, PTKP, PKP dibulatkan ribuan), karyawan DTP, honorarium bukan pegawai, PPh 26. Tabel TER resmi PP 58/2023 (125 baris) dengan verifikasi. | M |
| HR-PR-06 | **BPJS**: Kesehatan (perusahaan 4% / karyawan 1%, batas atas upah — verifikasi tarif terkini) dan Ketenagakerjaan (JHT 3,7%/2%, JP 2%/1% dengan batas atas, JKK, JKM, dan JKP bila berlaku); rekap iuran per program per karyawan; laporan iuran bulanan. | M |
| HR-PR-07 | **THR**: otomatis berdasarkan masa kerja (aturan keagamaan, mis. 1 bulan gaji untuk masa kerja ≥12 bulan, proporsional <12 bulan — verifikasi peraturan), THR progresif untuk karyawan baru (opsional). | M/S |
| HR-PR-08 | Slip gaji: nomor, rincian pendapatan/potongan, take home pay, tampil di ESS, unduh PDF, layout dapat diatur (logo, header, footer, kolom). Termasuk tanda tangan pada slip gaji (HR-PR-25 digabung). | M |
| HR-PR-09 | Kasbon & cicilan otomatis memotong payroll; reimbursement menambah payroll. | M |
| HR-PR-10 | Pembayaran gaji: ekspor daftar transfer (CSV/Excel) dan/atau integrasi bank payroll; satu atau lebih rekening per karyawan. Termasuk payment connect virtual account (HR-PR-18 digabung). | S |
| HR-PR-11 | Bukti potong **1721-A1** tahunan (nomor `A1/<tahun>/<urut>`, cetak/PDF, CSV). | S |
| HR-PR-12 | Payroll run: riwayat, kunci periode, jurnal hantar ke IAS, status sinkronisasi. | M |
| HR-PR-13 | Laporan payroll: ringkasan gaji (gaji pokok, tunjangan, potongan, THP), per departemen, rekap PPh 21, rekap BPJS, rekap lembur, rekap kasbon, biaya tenaga kerja per bulan (tren). | M |
| HR-PR-14 | Impor & ekspor data payroll untuk pelaporan pajak/bank (HR-PR-15 digabung). | S |

### 4.6 Time tracker, klien, dan tugas
| ID | Fitur | Prio |
|---|---|---|
| HR-TT-01 | Time tracker: tombol mulai/jeda/selesai, timer berjalan, catatan aktivitas, timesheet harian/mingguan; dapat masuk rekap jam kerja & lembur. | S |
| HR-TT-02 | Manajemen klien/proyek: data klien, proyek, tarif per jam, status. Termasuk pencatatan kunjungan klien terkait presensi (GPS + waktu + foto) (HR-ATT-20 digabung). | S |
| HR-TT-03 | Tugas: pembagian tugas ke karyawan, status (belum/sedang/selesai), tenggat, komentar, lampiran, pemantauan per tim. | S |

### 4.7 ESS (aplikasi karyawan)
| ID | Fitur | Prio |
|---|---|---|
| HR-ESS-01 | Presensi masuk/pulang dengan selfie/GPS/pengenalan wajah. | M |
| HR-ESS-02 | Ajukan cuti, izin, lembur, koreksi presensi, kasbon, reimbursement. | M |
| HR-ESS-03 | Lihat jadwal kerja & kalender libur. | M |
| HR-ESS-04 | Lihat slip gaji & riwayat gaji (PDF). | M |
| HR-ESS-05 | Lihat saldo cuti, status pengajuan, riwayat kehadiran. | M |
| HR-ESS-06 | Profil & data pribadi, ubah foto, rekening bank. | S |
| HR-ESS-07 | Notifikasi/pengingat presensi & approval. | M |
| HR-ESS-08 | Aplikasi **native Android & iOS** (Flutter — §6.4), bukan PWA. Satu aplikasi untuk presensi dan ESS; menu mengikuti peran. | M |

### 4.8 Persetujuan (approval)
- Satu mesin approval untuk cuti, izin, lembur, koreksi presensi, kasbon, reimbursement.
- Alur default: atasan langsung → HR; bisa bertingkat per jenis pengajuan/per departemen (Elite).
- Delegasi saat atasan cuti; notifikasi; riwayat approve/reject + catatan.
- Keputusan approval tercatat di log aktivitas.

### 4.9 Laporan & dasbor
- Dasbor HR: kehadiran hari ini, yang belum presensi, yang cuti/izin, pengajuan menunggu approval, kontrak akan habis, total payroll bulan ini.
- Laporan: rekap kehadiran, rekap lembur, rekap cuti, daftar karyawan & demografi, ringkasan payroll, rekap PPh 21 per masa, rekap BPJS per program, rekap kasbon, rekap reimbursement, biaya tenaga kerja per departemen/bulan.
- Ekspor CSV/Excel dan cetak PDF (seperti IAS: cetak dari browser).

### 4.10 Paket langganan yang disarankan
| Paket | Isi |
|---|---|
| **Gratis** | Data karyawan, absensi GPS + selfie lewat aplikasi native (Android & iOS), ESS, cuti & izin, struktur organisasi, time tracker |
| **PRO** | Payroll, lembur & THR otomatis, jadwal & shift, kasbon, slip gaji, absensi offline, integrasi IAS (jurnal otomatis), klien & tugas |
| **Elite** | PPh 21 & BPJS otomatis, approval bertingkat, reimbursement, face recognition + liveness, laporan lengkap, ID card |
| **Champion** | Rekrutmen, KPI, petty cash, inventaris aset, live tracking |

---


### 4.11 Fitur detail tambahan (paritas lanjutan GajiHub)

ID tambahan untuk fitur detail dari tabel perbandingan harga GajiHub yang belum punya ID di §4.1–4.10. Prioritas: M/S/C.

**Absensi**

| ID | Fitur | Prio |
|---|---|---|
| HR-ATT-15 | Validasi presensi via IP address (selain GPS). | S |
| HR-ATT-16 | Custom menu aplikasi mobile (menu mengikuti peran/paket). | C |
| HR-ATT-17 | Opsi input waktu manual (dengan approval). | S |
| HR-ATT-19 | Impor & ekspor data presensi. | S |
| HR-ATT-22 | Lock notifikasi aplikasi di website (pengaturan notifikasi per perangkat). | C |

**HRIS & organisasi**

| ID | Fitur | Prio |
|---|---|---|
| HR-ORG-07 | Sosial media internal (komunikasi antar karyawan di ESS). | C |
| HR-ORG-09 | Statistik karyawan (demografi, tren, grafik). | S |
| HR-ORG-10 | Pengumuman perusahaan (broadcast ke karyawan). | S |
| HR-EMP-13 | Cloud storage data karyawan (lampiran & dokumen). | C |

**Payroll**

| ID | Fitur | Prio |
|---|---|---|
| HR-PR-17 | Slip gaji tidak tetap (slip tambahan di luar periode). | S |
| HR-PR-19 | Multi NPWP pemotong. | S |
| HR-PR-21 | Tunjangan cuti (pembayaran cuti yang belum diambil). | S |
| HR-PR-23 | Mengurutkan komponen pendapatan/pemotongan di slip gaji. | C |

Catatan: fitur operasional (support, training, setting data, backup) dari tabel harga GajiHub tidak diberi ID karena bukan fitur produk; ditangani sebagai operasional/SLA.



### 4.12 Rencana implementasi Live Tracking (HR-ATT-11)

HR-ATT-11 ditingkatkan ke prioritas S. Rencana implementasi mengikuti kemampuan GajiHub Live Tracking (https://gajihub.com/live-tracking/): pantau posisi & aktivitas karyawan lapangan secara real time berbasis GPS, riwayat rute harian, jarak tempuh otomatis, blokir fake GPS, laporan durasi per lokasi, integrasi ke payroll (insentif/jarak tempuh). Cocok untuk sales, driver, canvasser, teknisi.

**1. Tujuan & ruang lingkup**
- Tujuan: transparansi produktivitas tim lapangan; tekan manipulasi absensi/rute fiktif; hitung insentif berbasis jarak/kunjungan otomatis.
- Ruang lingkup: aplikasi mobile native (presensi + ESS) sebagai pengirim lokasi; backend HR sebagai penerima & penyimpan; web admin HR untuk monitoring & laporan.
- Bukan: pengganti absensi masuk/pulang; live tracking adalah fitur terpisah yang aktif saat karyawan bekerja di lapangan (perjalanan dinas/kunjungan klien).

**2. Aktor & skenario**
- Karyawan lapangan: mulai/akhiri sesi tracking; lokasi dikirim otomatis; kunjungan klien dicatat.
- Atasan/HR: lihat peta real time, riwayat rute, jarak tempuh, durasi per lokasi.
- Payroll: jarak tempuh & kunjungan masuk perhitungan insentif.

**3. Kemampuan (fitur)**
- Mulai/akhiri sesi live tracking (tombol di aplikasi mobile).
- Kirim lokasi periodik (mis. tiap 30–60 detik atau saat berpindah > X meter) dengan GPS + timestamp + akurasi.
- Deteksi mock location/fake GPS → tolak & tandai.
- Riwayat rute harian (polyline) per karyawan per tanggal.
- Jarak tempuh otomatis (haversine/road distance) per hari.
- Laporan durasi di setiap lokasi (check-in kunjungan klien).
- Status real time: "aktif", "diam", "menuju lokasi".
- Integrasi kunjungan klien: catat lokasi GPS saat kunjungan (HR-TT-02).
- Integrasi payroll: jarak tempuh & jumlah kunjungan masuk komponen insentif (HR-PR-01).
- Privasi: tracking hanya saat sesi aktif (jam kerja lapangan); berhenti saat sesi diakhiri; persetujuan karyawan.

**4. Data model (usulan)**
- `tracking_sessions`: id, employee_id, company_id, start_at, end_at, status (active/ended), device_id.
- `tracking_points`: id, session_id, employee_id, lat, lng, accuracy_m, recorded_at, is_mock (bool), speed, heading.
- `client_visits`: id, employee_id, client_id, session_id, lat, lng, arrived_at, left_at, duration_min, notes, photo_url.
- Indeks: (employee_id, recorded_at), (session_id, recorded_at).
- Retensi: titik lokasi disimpan N hari (mis. 90 hari) lalu agregat; rute harian disimpan 1 tahun.

**5. Backend (Go, chi, pgx)**
- Endpoint:
  - POST /api/tracking/sessions (mulai sesi)
  - PATCH /api/tracking/sessions/{id} (akhiri sesi)
  - POST /api/tracking/points (batch kirim titik; idempoten per (session_id, recorded_at))
  - GET /api/tracking/live (daftar karyawan aktif + posisi terakhir) — untuk web admin
  - GET /api/tracking/sessions/{id}/route (rute + jarak tempuh)
  - GET /api/tracking/reports (jarak tempuh, durasi per lokasi, per karyawan/per periode)
  - POST /api/tracking/visits (catat kunjungan klien)
- Validasi: token karyawan; cek mock location flag; rate limit per karyawan.
- Agregasi jarak tempuh: hitung di server dari titik (haversine) atau gunakan jarak dari OS (jika dikirim).
- Webhook/notifikasi: opsional alert bila karyawan keluar area (geofence) atau diam terlalu lama.

**6. Mobile (Flutter/Kotlin)**
- Service lokasi latar belakang saat sesi aktif (foreground service Android / significant location iOS).
- Kirim batch titik saat online; antrean offline (SQLCipher/Room/Isar) jika tidak ada jaringan; unggah saat online.
- Deteksi mock location (Android: Settings.Secure; iOS: simulasi) → tandai titik, tolak di server.
- UI: tombol mulai/akhiri, status, peta rute hari ini (opsional), jumlah kunjungan & jarak.

**7. Web admin (SvelteKit)**
- Halaman "Live Tracking": peta (Leaflet/Mapbox) dengan marker karyawan aktif, status, last update.
- Halaman riwayat rute: pilih karyawan + tanggal → polyline + jarak tempuh + durasi per lokasi.
- Laporan: jarak tempuh per karyawan/per periode, kunjungan klien, produktivitas.
- Izin: atasan/HR lihat timnya; karyawan lihat rute sendiri (opsional).

**8. Integrasi**
- Payroll: jarak tempuh & kunjungan → komponen insentif (HR-PR-01). Data masuk saat payroll dihitung (HR-PR-03).
- Kunjungan klien: client_visits terhubung ke HR-TT-02 (manajemen klien).
- Absensi: live tracking tidak menggantikan presensi masuk/pulang; bisa dipakai untuk verifikasi lokasi presensi (HR-ATT-02).

**9. Privasi & kepatuhan (UU PDP)**
- Tracking hanya saat sesi aktif; karyawan harus menyetujui; bisa dimatikan.
- Data lokasi termasuk data pribadi: enkripsi saat transit & simpan; akses ketat per peran; retensi jelas; hapus saat karyawan keluar.
- Informasi ke karyawan: tujuan tracking (produktivitas, insentif, keamanan).

**10. Anti-fake GPS**
- Tolak mock location (Android location.isFromMockProvider / iOS).
- Cek konsistensi: kecepatan tidak mungkin, lompatan jarak, akurasi.
- Ikat 1 perangkat per karyawan (HR-ATT-04).
- Verifikasi server: tandai titik mencurigakan; alert ke HR.

**11. Roadmap**
- F1 (Gratis/PRO): dasar presensi GPS (sudah ada).
- F4 (Champion): live tracking penuh (sesi, rute, jarak tempuh, kunjungan, laporan, integrasi payroll).
- MVP live tracking: mulai/akhiri sesi + kirim titik + peta real time + riwayat rute + jarak tempuh. Kunjungan klien & integrasi payroll di fase berikutnya.

**12. KPI keberhasilan**
- % karyawan lapangan yang memakai live tracking.
- Penurunan rute fiktif / manipulasi absensi.
- Akurasi jarak tempuh vs klaim manual.
- Waktu HR untuk rekap produktivitas turun.

**13. Risiko**
- Baterai HP (optimasi interval pengiriman).
- Privasi & penerimaan karyawan (sosialisasi & persetujuan).
- Akurasi GPS di area buruk (fallback, tandai akurasi rendah).
- Biaya peta (pilih provider dengan free tier: Leaflet + OSM, atau Mapbox/Google dengan kuota).

**14. Ketergantungan**
- HR-ATT-01/02/04 (presensi native, geofence, anti-fake).
- HR-TT-02 (manajemen klien).
- HR-PR-01/03 (komponen gaji & hitung payroll).
- Aplikasi mobile native (§6.4).

Rencana detail juga dicatat di file terpisah: `rencana-live-tracking.md` (workspace eraya_hr).


## 5. Cara koneksi ke IAS (Intelligent Accounting System)

Ada **tiga jalur koneksi** yang saling melengkapi:

```
┌──────────────────────┐      1. Login OIDC + PKCE        ┌──────────────────────────┐
│                      │ ───────────────────────────────▶ │                          │
│      Eraya HR        │                                   │   Eraya SSO (sso_eraya)  │
│  (web admin + ESS)   │     2. API publik /api/v1        │                          │
│                      │ ───────────────────────────────▶ │       IAS / SIAK         │
│                      │ ◀─────────────────────────────── │  (accounting.eraya...)   │
│                      │     3. Webhook keluar (HTTPS)    │                          │
└──────────────────────┘                                   └──────────────────────────┘
```

### 5.1 Jalur 1 — Single Sign-On (Eraya SSO, OIDC + PKCE)
Tujuan: satu akun Eraya untuk masuk ke IAS dan Eraya HR; pengguna yang sama dikenali di kedua aplikasi.

**Langkah di sisi SSO:**
1. Daftarkan Eraya HR sebagai klien OIDC di `sso_eraya` (lewat `/apps` atau admin), atau pakai `cmd/klien` yang sudah ada.
2. Isi redirect URI, misalnya `https://hr.erayadigital.co.id/auth/eraya/callback` (dev: `http://localhost:<port>/auth/eraya/callback`). Samakan domain induk dengan IAS agar cookie `SameSite=Lax` aman.
3. Catat `client_id` dan `client_secret`.

**Env di Eraya HR:**
```env
SSO_ISSUER=https://sso.erayadigital.co.id
SSO_CLIENT_ID=eraya_hr
SSO_CLIENT_SECRET=<rahasia, jangan di repo>
SSO_REDIRECT_URI=https://hr.erayadigital.co.id/auth/eraya/callback
```

**Alur teknis (tiru `internal/auth/eraya.go` di IAS):**
1. Pengguna klik **Masuk dengan Eraya** → HR membuat `state`, `nonce`, dan `code_verifier` (PKCE S256), simpan di cookie sementara (`siak_oidc` di IAS; gunakan nama sendiri mis. `hr_oidc`).
2. Redirect ke authorization endpoint SSO: `response_type=code`, `scope=openid profile email`, `code_challenge=...`, `code_challenge_method=S256`, `nonce`, `state`, `redirect_uri`.
3. Callback: verifikasi `state`, tukar `code` + `code_verifier` di token endpoint, verifikasi `id_token` RS256 via JWKS (`/.well-known/jwks.json`), cek `nonce`, ambil `sub`, `email`, `email_verified`, `name`.
4. Cari identitas `(issuer, sub)` di tabel `account_identities` HR. Bila belum ada: cari akun dengan email terverifikasi yang sama → tautkan; bila belum ada akun → buat akun baru. Email tidak terverifikasi → tolak.
5. Terbitkan sesi HR (access token pendek + refresh cookie httpOnly). Logout memanggil `/oauth/logout` SSO bila sesi berasal dari SSO.

**Catatan:**
- MFA mengikuti SSO untuk akun SSO; untuk akun lokal HR, MFA TOTP wajib tersedia.
- Satu orang boleh punya kedua cara masuk; tidak boleh melepas cara masuk terakhir.
- SSO hanya untuk **login manusia** (web/mobile). Untuk mesin-ke-mesin HR → IAS pakai API key (§5.2).

### 5.2 Jalur 2 — API publik IAS (`/api/v1`) dengan API key + HMAC
Tujuan: Eraya HR mengirim data ke IAS (terutama **jurnal payroll**) dan membaca master data (COA, profil perusahaan, kas/bank).

**Langkah persiapan (dilakukan admin perusahaan di IAS):**
1. Masuk IAS sebagai pemilik/admin perusahaan (punya izin `settings.api`).
2. Buka **Pengaturan → API → Kunci API** → buat kunci:
   - Nama: `Eraya HR`.
   - Scope minimal: **`journal:write`** dan **`journal:read`**; tambah **`master:read`** bila HR perlu membaca COA/profil perusahaan; **`reports:read`** bila perlu neraca saldo.
   - Whitelist IP: isi IP publik server Eraya HR (disarankan).
   - Batas laju: sesuai beban (mis. 120–600 permintaan/menit).
3. Salin `key_id` (`sk_...`) dan `secret` (`ss_...`) **saat itu juga** — secret tidak bisa dilihat lagi.
4. Simpan di vault/secret manager Eraya HR (env `IAS_API_KEY_ID`, `IAS_API_SECRET`, `IAS_BASE_URL`, mis. `https://accounting.erayadigital.co.id`).

**Cara menandatangani setiap permintaan** (wajib untuk semua endpoint `/api/v1`):
```text
ts             = unix timestamp detik sekarang (string)
body_hash      = hex( SHA256( body_bytes ) )        // body kosong = sha256("")
string_to_sign = ts + "\n" + HTTP_METHOD + "\n" + RequestURI + "\n" + body_hash
signature      = hex( HMAC_SHA256( secret, string_to_sign ) )

Header:
  X-Siak-Key:       <key_id>
  X-Siak-Timestamp: <ts>
  X-Siak-Signature: <signature>
  Content-Type:     application/json   (bila ada body)
```
- `RequestURI` harus **persis** path + query yang dikirim (contoh `/api/v1/journals/eraya_hr/PAYROLL%2F2026-12%2FRUN-001` — perhatikan encoding).
- Selisih timestamp lebih dari 5 menit → ditolak `401`.
- Body dihitung dari byte mentah yang dikirim (jangan re-serialize setelah tanda tangan dibuat).

**Contoh Go (server HR):**
```go
func signIAS(secret, ts, method, uri string, body []byte) string {
    h := sha256.Sum256(body)
    m := hmac.New(sha256.New, []byte(secret))
    m.Write([]byte(ts + "\n" + method + "\n" + uri + "\n" + hex.EncodeToString(h[:])))
    return hex.EncodeToString(m.Sum(nil))
}

func postJournal(ctx context.Context, base, keyID, secret string, payload []byte) (*http.Response, error) {
    uri := "/api/v1/journals"
    ts := strconv.FormatInt(time.Now().Unix(), 10)
    req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+uri, bytes.NewReader(payload))
    if err != nil { return nil, err }
    req.Header.Set("Content-Type", "application/json")
    req.Header.Set("X-Siak-Key", keyID)
    req.Header.Set("X-Siak-Timestamp", ts)
    req.Header.Set("X-Siak-Signature", signIAS(secret, ts, http.MethodPost, uri, payload))
    return http.DefaultClient.Do(req)
}
```

**Contoh TypeScript/Node (mismodul integrasi di SvelteKit server):**
```ts
import { createHash, createHmac } from 'node:crypto';

export function signIAS(secret: string, ts: string, method: string, uri: string, body: string): string {
  const bodyHash = createHash('sha256').update(body).digest('hex');
  return createHmac('sha256', secret)
    .update(`${ts}\n${method}\n${uri}\n${bodyHash}`)
    .digest('hex');
}

export async function iasRequest(base: string, keyId: string, secret: string,
                                 method: string, uri: string, bodyObj?: unknown) {
  const body = bodyObj === undefined ? '' : JSON.stringify(bodyObj);
  const ts = Math.floor(Date.now() / 1000).toString();
  const res = await fetch(base + uri, {
    method,
    headers: {
      ...(body ? { 'Content-Type': 'application/json' } : {}),
      'X-Siak-Key': keyId,
      'X-Siak-Timestamp': ts,
      'X-Siak-Signature': signIAS(secret, ts, method, uri, body),
    },
    body: body || undefined,
  });
  if (!res.ok) throw new Error(`IAS ${res.status}: ${await res.text()}`);
  return res.json();
}
```

**Endpoint yang dipakai Eraya HR:**
| Kebutuhan HR | Endpoint IAS | Scope |
|---|---|---|
| Cek koneksi & profil perusahaan | `GET /api/v1/company` | `master:read` |
| Ambil daftar akun untuk pemetaan komponen gaji → akun | `GET /api/v1/accounts` | `master:read` |
| Ambil akun kas/bank untuk pembayaran gaji | `GET /api/v1/banking/accounts` | `banking:read` |
| Kirim jurnal payroll | `POST /api/v1/journals` | `journal:write` |
| Cek status jurnal (draf/posted/balik) | `GET /api/v1/journals/{source}/{ref}` | `journal:read` |
| Ubah draf sebelum diposting | `PUT /api/v1/journals/{source}/{ref}` | `journal:write` |
| Hapus draf (batal kirim) | `DELETE /api/v1/journals/{source}/{ref}` | `journal:write` |
| Verifikasi hasil (opsional) | `GET /api/v1/reports/trial-balance` | `reports:read` |

**Konvensi yang disarankan untuk jurnal payroll HR:**
- `source` = `eraya_hr` (tetap).
- `ref` = identitas unik payroll run, mis. `PAYROLL/2026-12/RUN-001` atau `PAYROLL/<company>/<periode>`.
- `date` = tanggal gajian / tanggal akhir periode (YYYY-MM-DD).
- Satu payroll run = **satu jurnal** seimbang. Bila perlu rinci per departemen, gunakan beberapa akun beban per departemen (karena baris jurnal luar belum mendukung pusat biaya) **atau** kirim beberapa jurnal dengan `ref` berbeda (`PAYROLL/2026-12/RUN-001/DEPT-A`).
- Contoh pemetaan akun (kode mengikuti COA perusahaan di IAS — harus bisa diatur di pengaturan integrasi HR, jangan di-hardcode):
  | Komponen | Akun | Debit | Kredit |
  |---|---|---|---|
  | Beban gaji pokok & tunjangan | Beban gaji (mis. 6101) | ✓ | |
  | Beban BPJS bagian perusahaan (mis. 6102) | Beban BPJS | ✓ | |
  | Utang PPh 21 | Utang PPh 21 (mis. 2108) | | ✓ |
  | Utang BPJS Kesehatan karyawan+perusahaan | Utang BPJS Kesehatan | | ✓ |
  | Utang BPJS Ketenagakerjaan | Utang BPJS TK | | ✓ |
  | Potongan kasbon | Piutang kasbon karyawan | | ✓ |
  | Gaji bersih dibayar dari bank | Bank (mis. 1101) | | ✓ |
  | Reimbursement (bila dibayar lewat payroll) | Utang reimbursement / Beban terkait | ✓/✓ | ✓/✓ |
- **Idempotensi**: kirim ulang dengan `(source, ref)` yang sama aman. Jangan ganti `ref` hanya karena timeout — cek dulu `GET /api/v1/journals/{source}/{ref}`.
- **Hanya draf**: IAS tidak menyediakan endpoint untuk memposting jurnal lewat API. Setelah HR mengirim, akuntan memeriksa dan memposting di IAS (atau proses persetujuan internal perusahaan).
- Bila payroll berubah setelah jurnal diposting: HR tidak bisa `PUT`. Buat jurnal koreksi sebagai kiriman baru (mis. `ref` berakhiran `/REV-1`) atau minta akuntan membalik jurnal di IAS, lalu kirim ulang.

**Pemetaan data master:**
- **Perusahaan**: HR menyimpan `ias_company_id` (UUID/identitas perusahaan IAS) dan nama perusahaan pada koneksi integrasi. Semua permintaan API memakai kunci milik perusahaan itu, jadi `company_id` sudah melekat pada kunci.
- **Akun (COA)**: HR mengambil `GET /api/v1/accounts`, lalu admin memetakan komponen gaji → kode akun di layar **Pengaturan → Integrasi → IAS**. Simpan kode akun (bukan hanya nama). Validasi ulang saat menyimpan.
- **Pusat biaya/departemen**: belum ada di API publik IAS. Opsi: (a) setiap departemen punya akun beban sendiri, (b) tambahkan dukungan label pusat biaya di jurnal luar IAS (perubahan di IAS), (c) kirim jurnal per departemen dengan `ref` berbeda.

### 5.3 Jalur 3 — Webhook keluar IAS → Eraya HR
Tujuan: HR tahu perubahan status di IAS tanpa polling (mis. jurnal payroll sudah diposting, periode ditutup, jurnal dibalik).

**Cara mendaftar:**
1. HR menyediakan endpoint HTTPS publik, mis. `https://hr.erayadigital.co.id/api/integrations/ias/webhook`. Harus HTTPS dan tidak boleh IP privat/loopback (IAS memblokir SSRF).
2. Di IAS: **Pengaturan → API → Webhook → Tambah**. Isi URL dan pilih event: minimal `journal.posted`, `journal.reversed`, `journal.updated`, `journal.deleted`, `period.closed`, `period.reopened` (opsional `payroll.processed`, `ping`).
3. IAS menampilkan **secret webhook** (`whsec_...` atau serupa) sekali saja. Simpan di HR (`IAS_WEBHOOK_SECRET`).
4. Uji dengan tombol **Test** (event `ping`); cek **Log pengiriman** di IAS.

**Cara HR memverifikasi webhook:**
- Header: `X-Siak-Signature: t=<unix>,v1=<hex>`.
  ```text
  expected = hex( HMAC_SHA256( webhook_secret, t + "." + raw_body ) )
  ```
  Bandingkan `v1` dengan `expected` memakai perbandingan waktu-konstan. Tolak bila selisih `t` terlalu jauh (mis. > 5 menit) atau tanda tangan salah. Respons 2xx cepat; proses berat dilakukan asinkron setelah commit (outbox/inbox pattern).
- `X-Siak-Event` memberi nama event; `X-Siak-Delivery` adalah UUID pengiriman (idempotensi: simpan agar tidak diproses ganda).
- Payload berisi `event` + `detail` (`id`, `ref`, `source` untuk jurnal kiriman luar).
- Contoh kegunaan: saat `journal.posted` dengan `detail.source == "eraya_hr"` → tandai payroll run di HR `synced` (posted) lengkap dengan nomor jurnal IAS.
- Bila HR belum bisa menyediakan HTTPS publik (mis. masih dev), gunakan polling `GET /api/v1/journals/{source}/{ref}` secara berkala sampai HTTPS siap. **Webhook IAS tidak menembak localhost.**

### 5.4 Alur end-to-end payroll → IAS (yang disarankan)

```
1. HR tutup periode absensi (cuti, lembur, keterlambatan, koreksi disetujui)
2. HR buat payroll run: hitung gaji, PPh 21 (TER/Desember), BPJS, THR, kasbon, reimbursement
3. HR pratinjau → finalisasi (lock). Slip gaji terbit & tampil di ESS
4. HR susun ringkasan jurnal:
     beban gaji + beban BPJS (debit) = utang PPh 21 + utang BPJS + potongan + kas/bank (kredit)
5. HR kirim ke IAS: POST /api/v1/journals  (source=eraya_hr, ref=PAYROLL/<periode>/<run>)
     → IAS menyimpan sebagai DRAFT, mengembalikan id + status "draft"
6. HR simpan status "terkirim/draf" + ID jurnal IAS
7. Akuntan memeriksa draft di IAS → POSTING
8. IAS mengirim webhook journal.posted → HR menandai payroll "terposting" + nomor jurnal
   (atau HR cek berkala GET /api/v1/journals/{source}/{ref})
9. IAS menghasilkan laporan keuangan & data pajak (PPh 21, 1721-A1, dll.)
```

**Kapan mengirim jurnal:** setelah payroll final. Bila payroll dihitung ulang sebelum diposting di IAS → `PUT` draf yang sama (ref sama). Bila sudah diposting → jurnal koreksi.

**Pembagian data pajak PPh 21 — dua opsi yang perlu diputuskan:**

| Opsi | Cara | Kelebihan | Kekurangan |
|---|---|---|---|
| **A. HR pemilik perhitungan PPh 21 & BPJS** (disarankan) | HR menghitung PPh 21 (TER + Desember), BPJS, membuat slip & 1721-A1; HR kirim ringkasan jurnal ke IAS. Modul payroll IAS tidak dipakai/ disembunyikan. | Satu sumber kebenaran; rincian lengkap; laporan HR konsisten | HR harus memelihara tabel TER & tarif BPJS; perlu uji hitung manual |
| **B. Manfaatkan modul PPh 21 IAS** | HR kirim bruto bulanan per karyawan ke IAS (butuh API baru), IAS hitung PPh 21 & 1721-A1 | Tidak duplikasi logika pajak IAS | IAS belum punya API payroll; IAS belum punya BPJS & rincian; data karyawan dobel (master karyawan IAS vs HR) |

Opsi A paling masuk akal untuk MVP. Opsi B bisa dipertimbangkan kemudian bila IAS menambah API payroll & BPJS.

### 5.5 Perubahan/dukungan yang mungkin perlu ditambahkan di IAS (opsional, di luar MVP)
- Scope baru (mis. `payroll:read`) dan event webhook payroll (`payroll.finalized`) bila HR perlu membaca hasil payroll IAS.
- Field `cost_center`/`department` pada baris jurnal eksternal (`ExtLine`) dan label pusat biaya di jurnal luar, agar laporan laba rugi per departemen di IAS cocok dengan HR.
- Endpoint master pusat biaya/cabang di `/api/v1`.
- Endpoint pratinjau/validasi jurnal eksternal (dry-run) agar HR bisa menampilkan pesan galat lebih awal.
- Pengaturan "auto-post" untuk sumber terpercaya (opsional; saat ini selalu draf).

---

## 6. Arsitektur teknis yang disarankan

### 6.1 Stack
- **Backend**: Go (chi, pgx/v5, goose, slog) — sama dengan IAS, agar pola RLS, auth, dan RBAC bisa dipakai ulang.
- **Database**: PostgreSQL 16, RLS per `company_id`/tenant; tabel direktori (akun, organisasi, perusahaan, keanggotaan) tanpa RLS dan dijaga service.
- **Redis**: rate limit, cache, antrean notifikasi.
- **Frontend admin**: SvelteKit SPA + Tailwind v4 + bits-ui + TanStack Query + zod; i18n (id sumber, minimal en; ikuti IAS 5 bahasa bila ingin konsisten).
- **Mobile (presensi + ESS)**: **native Android & iOS** dengan **Flutter** (rekomendasi, satu basis kode) atau **Kotlin** (Android-first, kontrol penuh kamera/ML) — lihat §6.4. PWA tidak dipakai karena presensi wajah, liveness, GPS latar belakang, deteksi mock location, dan antrean offline butuh akses native.
- **Pengenalan wajah**: model *computer vision* di perangkat (deteksi wajah + embedding) lalu verifikasi di server — **tidak memakai LLM, tidak memakai Jev, dan tidak wajib AWS** (§6.5).
- **Integrasi**: klien HTTP internal dengan modul `integration/ias` (tanda tangan HMAC, retry dengan backoff, idempotensi) + endpoint penerima webhook `/api/integrations/ias/webhook`.

### 6.2 Model data tingkat tinggi (usulan)
```
accounts (login) ── account_identities (issuer, sub) ── memberships ── organizations ── companies
                                                                                           ├─ branches/units
                                                                                           ├─ departments (pohon)
                                                                                           └─ positions

employees ── employee_contracts
          ├─ employee_documents
          ├─ employee_dependents
          ├─ employee_bank_accounts
          ├─ employee_components (nilai tunjangan/potongan)
          ├─ employee_shifts / work_schedules
          ├─ leave_balances ── leave_requests ── approvals
          ├─ attendance_logs (masuk/pulang, GPS, selfie, status, sumber, offline flag)
          ├─ attendance_corrections
          ├─ overtime_requests
          ├─ cash_advances (kasbon) ── installments
          └─ reimbursements ── payroll_run_lines

shifts ── shift_patterns
holidays
payroll_periods ── payroll_runs ── payroll_run_lines ── payslips
payroll_components (formula, jenis pendapatan/potongan, akun IAS terkait)
tax_settings (TER brackets per company, status verifikasi)
bpjs_settings (tarif & batas upah per program, tanggal berlaku)
integration_connections (ias company, base URL, key ref, akun mapping)
integration_sync_logs
webhook_inbox (idempotensi X-Siak-Delivery)
activity_log
```

### 6.3 Keamanan & kepatuhan
- Secret API key IAS, secret webhook, kunci enkripsi: di env/secret manager, **tidak** di DB polos dan **tidak** di repo. (IAS memakai `SECRET_KEY` untuk Seal/Open secret; HR butuh kunci serupa untuk rahasia integrasi & token sesi.)
- Enkripsi data sensitif karyawan (NPWP, NIK, nomor BPJS, rekening bank) dan batasi akses per peran.
- UU PDP: dasar pemrosesan data pribadi karyawan, retensi, hak akses, audit.
- Log aktivitas append-only; payroll final immutable (koreksi lewat run koreksi).
- Idempotensi: `Idempotency-Key` di API internal; `(source, ref)` untuk jurnal IAS; `X-Siak-Delivery` untuk webhook.
- Retry dengan backoff untuk kirim ke IAS; jangan pernah menandai payroll "terkirim" sebelum respons 2xx.
- Uji invarian: total debit = total kredit payroll; PPh 21 ≥ 0; THP = pendapatan − potongan; saldo cuti tidak negatif; jam lembur tidak melebihi batas.

### 6.4 Aplikasi mobile native: Flutter vs Kotlin

Satu aplikasi native (Android & iOS) untuk **presensi** dan **ESS**. Admin HR tetap di web. Pilih salah satu:

| Aspek | Flutter (rekomendasi) | Kotlin (native Android) |
|---|---|---|
| Bahasa | Dart | Kotlin (+ Swift untuk iOS) |
| Platform | Android + iOS, satu basis kode | Android; iOS perlu aplikasi terpisah (Swift) atau Kotlin Multiplatform |
| Kamera & model wajah | Plugin: `camera`, `google_mlkit_face_detection`, `tflite_flutter`, `geolocator`, `flutter_secure_storage`, `flutter_foreground_task`; pipeline wajah bisa ditulis sebagai plugin native (Kotlin/Swift) bila perlu | Akses penuh: CameraX, ML Kit, MediaPipe Tasks, LiteRT/TFLite, Play Integrity, FusedLocationProvider, WorkManager |
| Performa | Baik; overhead ada di jembatan frame kamera — proses di plugin native bila ingin cepat | Paling ringan; frame kamera langsung ke analyzer |
| Kecepatan rilis | Cepat untuk dua platform sekaligus, UI seragam | Cepat untuk Android; iOS menambah pekerjaan |
| Keamanan | Plugin standar tersedia; perlu plugin native untuk Play Integrity/App Attest | API keamanan platform langsung |

**Rekomendasi:**
- Pakai **Flutter** bila targetnya Android + iOS dan tim kecil — satu kode untuk layar presensi, riwayat, cuti, slip. Bagian berat (kamera + liveness + ekstraksi embedding) taruh di plugin native Kotlin/Swift milik sendiri supaya cepat dan konsisten.
- Pakai **Kotlin** bila prioritas awal Android saja (mayoritas karyawan lapangan di Indonesia memakai Android) dan ingin kontrol penuh kamera, sensor, serta Play Integrity. iOS ditambahkan kemudian dengan Swift/KMP.
- Jangan pakai PWA/hybrid murni (Capacitor) untuk presensi wajah: akses kamera, liveness, dan antrean offline terlalu bergantung WebView.

**Isi aplikasi (sama untuk Flutter/Kotlin):**
1. **Login**: Eraya SSO lewat browser aman (Custom Tabs/ASWebAuthenticationSession) + akun HR; token di Keychain/Keystore; daftarkan perangkat (ID perangkat + attestation) ke server.
2. **Presensi**: kamera depan, deteksi wajah waktu nyata, tantangan liveness, GPS + cek mock location, pencocokan wajah, kirim bukti presensi; antrean offline terenkripsi (SQLCipher/Room/Isar) + unggah saat online.
3. **ESS**: cuti/izin, lembur, koreksi presensi, kasbon, reimbursement, jadwal, slip gaji PDF, riwayat kehadiran, notifikasi lokal (pengingat shift).
4. **Pengerasan**: Play Integrity API (Android) / App Attest (iOS), root/jailbreak sebagai sinyal risiko, certificate pinning opsional, tidak simpan data sensitif tanpa enkripsi.
5. **API mobile**: `/api/mobile/v1` dengan access token pendek + refresh token, nonce attestation dari server, idempotency key untuk kirim presensi.

### 6.5 Pengenalan wajah untuk presensi (tanpa LLM)

**Jawaban singkat:** tidak perlu **LLM**, tidak perlu **Jev (TypeSafe AI)**, dan **tidak perlu AWS**. Pengenalan wajah memakai **model computer vision khusus wajah**: gambar wajah diubah menjadi **vektor embedding** (deretan angka, mis. 128–512 angka), lalu kemiripan dua vektor dihitung. Model ini bisa berjalan **lokal di HP** (on-device, lihat tabel "Pilihan model"). Liveness juga memakai model/aturan CV ringan, bukan LLM. Cloud API seperti AWS Rekognition bersifat opsional, bukan wajib.

**Tentang Jev (TypeSafe AI, typesafe.ai):** Jev adalah *System One model* — model yang menerima teks/gambar dan mengembalikan keputusan bertipe (pilihan, skor, ya/tidak dengan probabilitas). Jev cepat dan murah, tetapi ia menilai **isi** (mis. "apakah dokumen ini KTP?", "apakah foto ini memakai seragam?"), bukan mencocokkan identitas wajah. Untuk verifikasi 1:1 dibutuhkan vektor embedding dan ambang kemiripan yang terkalibrasi — itu pekerjaan model *face recognition* (MobileFaceNet/ArcFace), bukan Jev. Jadi **Jev tidak dipakai di alur presensi wajah**. Jev bisa dipertimbangkan nanti untuk pemeriksaan sisi HR yang sifatnya ya/tidak atas teks/gambar, mis. validasi kelengkapan dokumen karyawan atau klasifikasi isi pengajuan; ini opsional dan di luar MVP.

**Alur 1 — Pendaftaran wajah (enrollment):**
1. HR memverifikasi identitas karyawan (KTP/foto). Dilakukan sekali saat onboarding, atau ulang bila kualitas gagal.
2. Karyawan merekam wajah di aplikasi: 3–5 sampel (depan netral, senyum, toleh ringan) dengan panduan pencahayaan dan posisi.
3. Di perangkat: deteksi wajah → liveness → cek kualitas (blur, pose, pencahayaan, ekspresi) → ekstrak embedding tiap sampel → rata-rata menjadi **templat wajah**.
4. Kirim **templat embedding** (bukan foto mentah) ke server, disimpan terenkripsi. Foto referensi hanya disimpan bila kebijakan/persetujuan mengizinkan, untuk audit.

**Alur 2 — Presensi harian (verifikasi 1:1):**
1. Karyawan sudah login di perangkat, jadi identitasnya sudah diketahui — sistem hanya mencocokkan wajah dengan templat **miliknya sendiri** (1:1). Ini lebih cepat dan lebih akurat daripada 1:N (mencari di semua karyawan).
2. Aplikasi: deteksi wajah → tantangan liveness acak (kedip, senyum, toleh kiri/kanan, dekatkan wajah) → ekstrak embedding → kirim embedding + skor liveness + GPS + waktu + metadata perangkat ke server.
3. Server menghitung kemiripan (cosine similarity) dengan templat karyawan: lulus di atas ambang, tolak di bawah ambang bawah, minta ulang di antaranya. Ambang awal contoh 0,65–0,75 untuk model ArcFace — **wajib dikalibrasi dengan data nyata**. Simpan skor, bukan gambar (opsional thumbnail audit terenkripsi).
4. Presensi ditolak bila wajah tidak cocok, liveness gagal, GPS di luar geofence, mock location terdeteksi, atau aplikasi/perangkat tidak sah.

**Pilihan model:**
| Pendekatan | Komponen | Kelebihan | Kekurangan |
|---|---|---|---|
| **On-device (disarankan)** | Deteksi: ML Kit Face Detection / MediaPipe Face Landmarker. Embedding: MobileFaceNet/ArcFace versi mobile (TFLite/LiteRT di Android, CoreML di iOS). Liveness: tantangan gerak + model anti-spoof ringan | Gratis tanpa biaya per panggilan, cepat, bisa offline, data biometrik tidak keluar HP | Perlu kerja integrasi & kalibrasi; kualitas tergantung kamera |
| Server self-hosted | InsightFace (ArcFace, ONNX) di server HR untuk verifikasi ulang atau dedup enrollment | Akurasi tinggi, tidak butuh GPU untuk beban kecil, data tetap di infrastruktur sendiri | Hanya bisa saat online; foto/embedding dikirim ke server |
| Cloud API (opsional) | AWS Rekognition, Azure AI Face, Face++ | Paling cepat jadi, akurasi terkelola | Biaya per panggilan (mahal jika ribuan presensi/hari), data biometrik keluar ke pihak ketiga, terikat vendor |

**Kesimpulan pilihan:** on-device sudah cukup untuk absensi wajah — tanpa AWS, tanpa biaya per panggilan, dan bisa offline. Contoh komponen lokal yang terbukti: ML Kit/MediaPipe untuk deteksi, model embedding TFLite/LiteRT (~5–37 MB, embedding 128–512 angka, puluhan milidetik per wajah), plus model anti-spoof ringan. **Perhatian lisensi:** bobot MobileFaceNet/ArcFace dan model InsightFace (buffalo_l dll.) hanya untuk riset/non-komersial; untuk produk komersial pilih bobot Apache-2.0 seperti **SFace** atau **AuraFace**, atau beli lisensi komersial. AWS Rekognition tidak diperlukan. Perbandingan lengkap opsi (on-device, SDK komersial, server, cloud) ada di `PERBANDINGAN-OPSI-ABSENSI-WAJAH.md`.

**Liveness / anti-tipu:**
- Wajib tantangan gerak **acak** (bukan urutan tetap) agar video rekaman tidak lolos.
- Tambah analisis pasif (tekstur kulit, pantulan layar, kedalaman) bila tersedia.
- Deteksi wajah biasa saja **tidak cukup**: foto cetak atau layar HP bisa lolos. Karena itu liveness + device binding + verifikasi server harus aktif bersama.
- Device binding: satu karyawan satu perangkat terdaftar (bisa di-reset oleh HR dengan audit); cegah presensi titipan.

**Offline:**
- Templat embedding karyawan yang login di-cache terenkripsi di perangkat (hanya miliknya).
- Saat offline: liveness + pencocokan 1:1 lokal → simpan bukti (skor, waktu, GPS, embedding sesi terenkripsi) di antrean → unggah saat online → server verifikasi ulang terhadap templat dan menandai "terlambat unggah".
- Pilihan lebih konservatif: offline hanya menyimpan foto + GPS, pencocokan wajah dilakukan server saat unggah. Putuskan sesuai kebijakan perusahaan.

**Privasi & kepatuhan (UU PDP):**
- Templat wajah termasuk **data biometrik** (data pribadi spesifik): perlu dasar pemrosesan dan persetujuan karyawan, tujuan dibatasi untuk presensi.
- Enkripsi saat disimpan dan saat dikirim (TLS + kolom/KMS terenkripsi), akses ketat per peran, retensi jelas, hapus saat karyawan keluar.
- Jangan pernah menulis foto/embedding ke log atau pesan galat. Beri fallback non-biometrik (PIN + persetujuan atasan/koreksi HR) agar karyawan yang gagal cocok tetap bisa absen.

**Biaya & usaha:** on-device praktis tanpa biaya lisensi (model open-source); biaya utama adalah pengembangan, pengujian lintas perangkat, dan kalibrasi ambang. Cloud API menambah biaya per transaksi dan risiko kepatuhan.

---

## 7. Roadmap bertahap (usulan)

| Fase | Isi | Kriteria selesai |
|---|---|---|
| **F0 — Fondasi** | Repo backend + web admin, skeleton **aplikasi mobile native** (Flutter/Kotlin) + login, login Eraya SSO + akun sendiri, organisasi/perusahaan/keanggotaan, RBAC, RLS, log aktivitas, integrasi IAS dasar (kunci API + uji `GET /api/v1/company`) | Dua perusahaan terisolasi; login SSO & lokal di web dan mobile; koneksi ke IAS berhasil |
| **F1 — HR inti + Gratis** | Data karyawan, struktur organisasi, impor CSV, **aplikasi native** presensi GPS + selfie, geofence, shift/jadwal, cuti & izin, ESS dasar di mobile, approval dasar, time tracker dasar | Karyawan bisa absen lewat aplikasi native & ajukan cuti; rekap kehadiran benar |
| **F2 — Payroll** | Komponen gaji, hitung gaji dari absensi, lembur, kasbon, THR, slip gaji, PPh 21 TER & Desember, **kirim jurnal payroll ke IAS** (draf + status), pengaturan mapping akun & koneksi IAS, laporan payroll, klien & tugas | Payroll final → jurnal draf muncul di IAS dengan angka seimbang; posting di IAS → webhook menandai status |
| **F3 — BPJS & Elite** | BPJS Kesehatan & Ketenagakerjaan, 1721-A1, reimbursement, approval bertingkat, **face recognition 1:1 + liveness + device binding**, absensi offline, laporan lengkap | Rekap BPJS & PPh 21 cocok dengan hitung manual; A1 bisa diunduh; presensi wajah lulus uji liveness (foto/layar ditolak) |
| **F4 — Champion** | Rekrutmen, KPI, petty cash, inventaris aset, live tracking, integrasi bank payroll | Rilis paket Champion |

---

## 8. Risiko dan hal yang perlu diverifikasi

| Risiko / hal | Catatan & mitigasi |
|---|---|
| Tarif & aturan pajak/BPJS berubah | Buat tarif bertanggal berlaku (seperti `tax_rules` IAS), status `needs_review`, verifikasi ke konsultan/resmi sebelum dipakai. Tabel TER 125 baris ikuti PP 58/2023. |
| Perhitungan PPh 21 Desember & THR | Uji dengan kasus hitung manual; bandingkan dengan modul PPh 21 IAS untuk validasi silang. |
| Batasan API IAS: jurnal luar selalu draf | HR tidak bisa auto-post; akuntan tetap memposting. Rencanakan UI status (draf di IAS / terposting / dibalik). |
| Baris jurnal luar belum punya pusat biaya/departemen | Pakai akun beban per departemen atau kirim jurnal per departemen; usulkan penambahan field di IAS. |
| Webhook IAS wajib HTTPS & memblokir IP privat | Sediakan endpoint HTTPS publik; saat dev gunakan polling status jurnal. |
| Batas laju & kunci API | Default 120/menit; payroll biasanya cukup. Maks 20 kunci & 10 webhook per perusahaan. Rotasi kunci bila bocor (revoke lalu buat baru). |
| Data karyawan dobel dengan modul payroll IAS | Putuskan: HR sebagai sumber utama; modul payroll IAS tidak diisi paralel, atau disinkronkan sekali di awal. |
| Absensi online tidak selalu tersedia | Mode offline + tanda unggah; aturan penolakan saat data tidak valid (fake GPS). |
| Akurasi & penerimaan pengenalan wajah | Kalibrasi ambang dengan data nyata (cahaya, masker, kacamata, hijab, warna kulit); siapkan fallback PIN/koreksi HR; uji liveness terhadap foto cetak/layar/video. |
| Data biometrik (UU PDP) | Persetujuan karyawan, enkripsi templat, batasi tujuan, retensi & hapus saat keluar; jangan kirim data wajah ke pihak ketiga tanpa dasar jelas. |
| Keamanan secret & data pribadi | Enkripsi di DB, vault/env untuk secret, kontrol akses ketat, audit. Jangan pernah kirim secret di chat/log. |

### Pertanyaan terbuka untuk pemilik produk
1. Batas waktu (Q): apakah HR menggantikan modul payroll IAS atau berjalan berdampingan (opsi A vs B §5.4)?
2. Aplikasi mobile: sudah diputuskan **native**. Pilih **Flutter** (Android + iOS satu kode, rekomendasi) atau **Kotlin** (Android dulu)? Lihat perbandingan di §6.4.
3. Perlu login satu akun Eraya (SSO) untuk karyawan juga, atau cukup undangan email + akun HR sendiri?
4. Siapa yang boleh memfinalisasi payroll (HR saja, atau HR + pemilik/approval)?
5. Apakah laporan per departemen di IAS wajib sejak F2 (menentukan apakah perlu ubah IAS untuk label pusat biaya)?
6. Bagaimana perlakuan karyawan yang juga tercatat di master payroll IAS lama (migrasi)?

---

## 9. Lampiran — Referensi cepat IAS untuk tim Eraya HR

### 9.1 Berkas IAS yang relevan
| Berkas | Isi |
|---|---|
| `AGENTS.md` | Peta dokumen & keputusan terkunci |
| `workspace/prd/PRD-SIAK-Accounting.md` | PRD induk |
| `workspace/prd/PRD-SIAK-Pajak.md` | Pajak (PPh 21, TER, PPN, Coretax) |
| `docs/PANDUAN-PENGGUNA.md` | Panduan fitur & cara pakai (termasuk §4.4 PPh 21 karyawan) |
| `docs/DEV-ENV.md` | Menjalankan dev, port, referensi API |
| `docs/AKUN-DEV.md` | Kredensial dev (git-ignored) |
| `source/backend/internal/auth/eraya.go` | Contoh klien OIDC + PKCE |
| `source/backend/internal/integration/hmac.go` | Verifikasi API key + HMAC |
| `source/backend/internal/integration/keys.go` | Kunci API, scope, webhook endpoint |
| `source/backend/internal/integration/webhook.go` | Pengiriman webhook, tanda tangan, retry |
| `source/backend/internal/ledger/ext_journal.go` | Jurnal dari sumber luar (bentuk data & aturan) |
| `source/backend/internal/activity/activity.go` | Daftar event webhook |
| `source/web/src/lib/apidocs.gen.json` | Referensi API hasil generator |

### 9.2 Kode error API IAS yang mungkin ditemui
| HTTP | `error` | Arti |
|---|---|---|
| 400 | `invalid_input` | Data tidak valid / tidak seimbang / format salah |
| 401 | `invalid_credentials` | Key/tanda tangan/timestamp salah |
| 403 | `ip_not_allowed` | IP pengirim tidak ada di whitelist |
| 403 | `insufficient_scope` | Kunci tidak punya scope yang dibutuhkan |
| 404 | `not_found` | Jurnal `(source, ref)` tidak ada |
| 409 | `limit_reached` | Batas jumlah kunci/webhook tercapai |
| 429 | `rate_limited` | Lewat batas laju (lihat `Retry-After`) |

### 9.3 Environment variable usulan Eraya HR (integrasi)
```env
# Aplikasi
HTTP_ADDR=:8084
WEB_BASE_URL=https://hr.erayadigital.co.id
DATABASE_URL=postgres://eraya_hr_app:...@localhost:5441/eraya_hr?sslmode=disable
DATABASE_OWNER_URL=postgres://eraya_hr:...@localhost:5441/eraya_hr?sslmode=disable
REDIS_URL=redis://localhost:6390/1
SECRET_KEY=<32 byte base64>
SMTP_ADDR=...
MAIL_FROM="Eraya HR <noreply@localhost>"

# Eraya SSO (login manusia)
SSO_ISSUER=https://sso.erayadigital.co.id
SSO_CLIENT_ID=eraya_hr
SSO_CLIENT_SECRET=<rahasia>
SSO_REDIRECT_URI=https://hr.erayadigital.co.id/auth/eraya/callback

# IAS — API publik (mesin-ke-mesin)
IAS_BASE_URL=https://accounting.erayadigital.co.id
IAS_API_KEY_ID=sk_...
IAS_API_SECRET=ss_...
# Webhook masuk dari IAS (opsional sampai HTTPS publik siap)
IAS_WEBHOOK_SECRET=<secret dari IAS>
```

### 9.4 Sumber riset
- Gajihub: `https://gajihub.com/`, `/hris`, `/absensi`, `/payroll`, `/ess`, `/harga`, `/bpjs`, `/rekrutmen`, `/analisa-data` (dibaca 2026-12-19).
- IAS: kode dan dokumen di `D:\Coding\apps\eraya_accounting` (dibaca 2026-12-19).
