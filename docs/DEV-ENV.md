# Dev Environment — Eraya HR

Status: F0 (backend + web + mobile). Membutuhkan Go 1.24+ (dites dengan 1.27), Bun, Flutter 3.47+, Docker Desktop, PowerShell.

Ingin langsung memakai HR dan IAS tanpa memasang Go/Bun? Lihat `source/deploy/local/README.md` (semuanya di Docker).

## 1. Jalankan database & Redis

```bash
cd source/deploy
docker compose -f docker-compose.dev.yml up -d
```

Yang dibuat:
- PostgreSQL 16 di `127.0.0.1:5441`, database `eraya_hr`, pemilik `eraya_hr` / `eraya_hr_dev`.
- Role runtime `eraya_hr_app` / `eraya_hr_app_dev` (non-owner, supaya RLS berlaku), dibuat oleh `initdb/01-roles.sh`.
- Redis 7 di `127.0.0.1:6391`.

Hentikan: `docker compose -f docker-compose.dev.yml down`. Hapus data: tambahkan `-v`.

## 2. Konfigurasi

```bash
cd ../backend
cp .env.example .env
```

Isi `SECRET_KEY` dengan 32 byte acak base64:

```bash
openssl rand -base64 32
```

`.env` tidak boleh di-commit.

## 3. Migrasi

```bash
go run ./cmd/migrate
```

Migrasi juga berjalan otomatis saat `cmd/api` start. Urutan F0: `0001_extensions`, `0002_directory`, `0003_rbac`, `0004_org_structure`.

## 4. Akun pemilik pertama

```bash
go run ./cmd/bootstrap -email owner@contoh.id -password 'Rahasia123!' -name 'Pemilik' -org 'Yayasan Contoh' -company 'RS Contoh'
```

Perintah ini membuat akun, organisasi, perusahaan, peran sistem, dan keanggotaan pemilik dalam satu transaksi. Jalankan sekali per instalasi; bila email sudah ada, perintah gagal tanpa mengubah data.

Akun uji peran **pegawai** (`employee`) di DB dev lokal: `pegawai@contoh.id` / `Pegawai123!` — karyawan `PGW001` "Budi Pegawai", atasan = Pemilik Uji. Akun ini dibuat manual sebelum ada fitur tambah anggota; kini anggota baru dibuat dari web `/members` (`POST /api/v1/members`). Di DB dev semua karyawan memakai shift "Pagi" 08:00–12:00 dan Budi diizinkan WFH.

## 5. Jalankan API

```bash
go run ./cmd/api
```

Dengarkan di `:8084`. Cek:

```bash
curl http://localhost:8084/healthz
curl http://localhost:8084/readyz
```

Masuk dan ambil daftar perusahaan:

```bash
curl -s -X POST http://localhost:8084/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"owner@contoh.id","password":"Rahasia123!"}'
# salin access_token, lalu:
curl -s http://localhost:8084/api/v1/companies -H "Authorization: Bearer <access_token>"
```

Endpoint F0 lain: `POST /api/v1/auth/refresh`, `POST /api/v1/auth/logout`, `GET /api/v1/auth/me`, `POST /api/v1/auth/switch-company`, `GET /api/v1/auth/sessions`, `DELETE /api/v1/auth/sessions/{id}`, `GET /api/v1/auth/sso/start`, `GET /api/v1/auth/sso/callback`, `POST /api/v1/companies`, `GET /api/v1/roles`, `GET /api/v1/members`, `GET /api/v1/integration/ias/test` (butuh `IAS_*` di env). Kontrak lengkap: `source/backend/api/openapi.yaml`.

## 5a. Eraya SSO (OIDC authorization code + PKCE)

Isi di `source/backend/.env` lalu restart API:

```
SSO_ISSUER=https://sso.contoh.id
SSO_CLIENT_ID=eraya-hr
SSO_CLIENT_SECRET=rahasia-klien
SSO_REDIRECT_URI=http://127.0.0.1:8084/api/v1/auth/sso/callback
```

- Discovery dibaca dari `<SSO_ISSUER>/.well-known/openid-configuration`.
- `SSO_REDIRECT_URI` harus terdaftar di penyedia SSO (web: `WEB_BASE_URL`).
- Bila kosong, tombol SSO menampilkan `HR-AUTH-010` (503).
- Callback mengarahkan browser ke `WEB_BASE_URL` dengan sesi di cookie HttpOnly (host `SSO_REDIRECT_URI` dan `WEB_BASE_URL` harus sama; portnya boleh beda); web lalu membuka dasbor. Akun baru dibuat otomatis saat login SSO pertama (tertaut lewat `account_identities`), tanpa kata sandi lokal.

## 5a-2. HR sebagai server login IAS (OIDC)

Isi di `source/backend/.env` lalu restart API:

```
WEB_BASE_URL=http://127.0.0.1:5204
IAS_WEB_URL=http://localhost:5203
IAS_SSO_CLIENT_SECRET=<openssl rand -hex 32>
OIDC_SIGNING_KEY=<openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 | openssl base64 -A>
```

Peralihan di server nyata: `docs/PERALIHAN-LOGIN-IAS.md`. Di IAS: `SSO_PROVIDER=hr`, `SSO_ISSUER=http://127.0.0.1:5204/api/oidc`, `SSO_CLIENT_ID=ias`, `SSO_CLIENT_SECRET` sama dengan `IAS_SSO_CLIENT_SECRET`, `SSO_REDIRECT_URI=http://localhost:5203/auth/eraya/callback`.

- `SSO_ISSUER` harus sama persis dengan `<WEB_BASE_URL>/api/oidc`. Cek: `curl http://127.0.0.1:5204/api/oidc/.well-known/openid-configuration` (web dan API harus jalan).
- **`localhost` dan `127.0.0.1` tidak bisa ditukar.** Cookie sesi HR berlaku per host: bila web HR dibuka di `127.0.0.1` tetapi `WEB_BASE_URL` memakai `localhost`, pengguna diminta login lagi saat membuka IAS dan logout dari IAS tidak mengeluarkan sesi yang satunya. `.env` lama yang masih memakai `http://localhost:5204` perlu diubah ke `http://127.0.0.1:5204`.
- Akses, peran, dan logout dikirim HR ke IAS lewat kunci API IAS (web `/settings/ias`). Kunci itu butuh scope `members:write` (IAS: Pengaturan → API; kunci lama bisa diubah tanpa membuat yang baru), selain `master:read` dan `journal:*` untuk payroll. Yang gagal terkirim diulang `cmd/worker`, jadi worker harus jalan; alasannya tampil di `/members`.
- Ganti `OIDC_SIGNING_KEY` = restart API; IAS mengambil kunci baru dari `jwks`. Hanya login yang sedang berjalan yang gagal.

## 5b. Web admin (SvelteKit)

```bash
cd source/web
cp .env.example .env        # VITE_API_BASE_URL=http://localhost:8084
bun install
bun run dev                 # http://127.0.0.1:5204
```

Halaman F0: `/login` (akun HR + Eraya SSO), `/` (dasbor), `/members` (anggota & peran), `/settings/ias` (form kredensial IAS + tes koneksi). SPA (`ssr=false`), token di `localStorage`.

## 5c. Mobile (Flutter)

```bash
cd source/mobile
flutter pub get
flutter run --dart-define=API_BASE_URL=http://10.0.2.2:8084   # 10.0.2.2 = localhost host dari emulator Android

# APK uji di HP yang Opsi pengembangnya aktif (jangan dibagikan ke karyawan)
flutter build apk --release --target-platform android-arm64 --dart-define=API_BASE_URL=https://hr.erayadigital.co.id --dart-define=ALLOW_DEV_OPTIONS=true

# APK rilis untuk karyawan: butuh android/key.properties (storeFile, storePassword, keyAlias, keyPassword), tanpa itu tertanda kunci debug
flutter build apk --release --target-platform android-arm,android-arm64 --dart-define=API_BASE_URL=https://hr.erayadigital.co.id
```

Halaman F0: login akun HR, login Eraya SSO (browser), beranda profil, daftar perangkat/sesi aktif + cabut sesi. Token akses, refresh, dan profil singkat disimpan terenkripsi di perangkat lewat `flutter_secure_storage` (`lib/core/storage/token_store.dart`).

## 5d. F1 (HR inti)

Setelah login web: `/employees` (tambah + impor CSV), `/org` (cabang, departemen, jabatan, shift, hari libur, lokasi presensi/geofence), `/attendance` (rekap + koreksi presensi), `/leave` (jenis cuti, pengajuan, persetujuan), `/` (ringkasan dasbor).

Data yang dibutuhkan agar presensi mobile bisa diuji:
1. Buat shift (mis. 08:00–16:00, toleransi 15 menit) di `/org` tab Shift.
2. Buat lokasi presensi (latitude, longitude, radius) di tab Lokasi Presensi. Tanpa lokasi, geofence nonaktif (presensi dari mana pun diizinkan).
3. Buat karyawan di `/employees` dengan email yang sama dengan akun login Anda (akun otomatis tertaut ke karyawan saat presensi pertama) dan pilih shift.

Endpoint F1 utama (kontrak lengkap di `source/backend/api/openapi.yaml`):
- Mobile/ESS: `GET /api/mobile/v1/attendance/today`, `POST /api/mobile/v1/attendance/check-in`, `POST /api/mobile/v1/attendance/check-out`, `GET /api/mobile/v1/me/attendance`, `GET /api/mobile/v1/me/leave-balances`.
- Web/admin: `GET/POST /api/v1/branches|departments|positions|shifts|holidays|attendance-locations`, `GET/POST /api/v1/employees`, `POST /api/v1/employees/import`, `GET/PUT/DELETE /api/v1/employees/{id}`, `GET/POST /api/v1/employees/{id}/contracts`, `GET /api/v1/attendance`, `GET/POST /api/v1/attendance-corrections`, `POST /api/v1/attendance-corrections/{id}/approve|reject`, `GET/POST /api/v1/leave-types`, `GET/POST /api/v1/leave-requests`, `POST /api/v1/leave-requests/{id}/approve|reject`, `GET /api/v1/leave-balances`, `GET/POST /api/v1/time-entries`, `POST /api/v1/time-entries/{id}/stop`, `GET /api/v1/dashboard/summary`.

Presensi mobile mengirim `latitude`, `longitude`, `accuracy_m`, `selfie` (data URL gambar base64). Server menolak (422 `HR-ATT-003`) bila di luar radius geofence, dan menolak presensi ganda (409). Aplikasi mobile mengirim header `X-Device-ID` (UUID tersimpan di penyimpanan aman): presensi/daftar wajah pertama mengikat karyawan ke perangkat itu (kolom `employees.device_id`/`device_bound_at`); perangkat lain ditolak 422 `HR-ATT-013`. HR mereset lewat tombol **Reset** di kolom Perangkat `/employees` atau `DELETE /api/v1/employees/{id}/device`. Templat wajah terlihat di kolom Wajah `/employees` dan bisa dihapus HR lewat `DELETE /api/v1/employees/{id}/face` (`GET /api/v1/attendance/faces` hanya metadata).

## 5e. F2 (Payroll)

Halaman web `/payroll` memiliki tab: Payroll (run bulanan/THR: buat → hitung → finalisasi → kirim ke IAS), Gaji Karyawan (komponen per karyawan), Komponen, Lembur, Kasbon, Mapping IAS. Admin perlu mengisi gaji karyawan (minimal komponen GP = Gaji Pokok) dan status PTKP karyawan (kolom `ptkp_status`, bawaan TK/0) sebelum menghitung payroll.

Aturan hitung MVP:
- **Gaji bulanan**: bruto = komponen pendapatan tetap + uang lembur approved; potongan = komponen potongan tetap + potongan alpa (gaji pokok × hari kerja tanpa kehadiran/cuti approved ÷ hari kerja efektif sejak bergabung; Senin–Jumat di luar hari libur) + cicilan kasbon aktif (min cicilan, sisa kasbon).
- **PPh 21**: masa Jan–Nov memakai tarif efektif rata-rata (TER) PP 58/2023 kategori A/B/C sesuai PTKP; masa Des memakai Pasal 17 (bruto YTD − biaya jabatan 5% maks Rp6 jt − PTKP, PKP dibulatkan ke bawah ribuan) dikurangi PPh yang sudah dipotong. THR memakai TER pada bulan dibayarkan; nilai THR = upah bulanan × masa kerja bulan penuh ÷ 12 (maks 1×, minimal 1 bulan).
- **Lembur**: jam pertama 1,5×, jam berikutnya 2×; upah sejam = gaji pokok ÷ 173.
- **Finalisasi**: memberi nomor slip `SLIP/<YYYYMM>/<RUN>/<seq>` dan mengurangi sisa kasbon; setelah final, run terkunci (hitung ulang → 409).
- **Jurnal IAS**: setelah final, isi mapping akun (`expense_salary`, `payable_tax`, `payable_net`, `receivable_loan`, `payable_other`) lalu "Kirim ke IAS". Kredensial IAS diatur per perusahaan di web `/settings/ias` (disimpan terenkripsi AES-256-GCM di tabel `ias_credentials`; secret tidak pernah ditampilkan lagi). Bila belum diisi, server memakai fallback env `IAS_BASE_URL`, `IAS_API_KEY_ID`, `IAS_API_SECRET` (scope `journal:write`, `journal:read`). Jurnal dikirim sebagai draf dengan `source=eraya_hr`, `ref=PAYROLL/<periode>/<run_no>`. Tanpa kredensial, endpoint mengembalikan 503 `HR-IAS-001`.
- **Webhook IAS**: `POST /api/integrations/ias/webhook` memverifikasi `X-Siak-Signature: t=...,v1=...` dengan `IAS_WEBHOOK_SECRET`; event `journal.posted`/`journal.reversed` memperbarui `ias_status` run. `IAS_WEBHOOK_SECRET` **wajib diisi** di `.env`; bila kosong endpoint menjawab 503 `HR-IAS-004`. Tanda tangan salah atau kedaluwarsa (>5 menit) ditolak 401 `HR-IAS-005`. Di dev lokal IAS tidak bisa menembak localhost; gunakan tombol "Cek status IAS" (polling `GET /api/v1/journals/{source}/{ref}`) atau uji webhook lewat `cmd/mock-ias` (lihat 5f).
- **Slip gaji**: web `/payroll` → Lihat → Unduh PDF; mobile → menu Slip Gaji (daftar + rincian, endpoint PDF ESS tersedia).

Endpoint F2: lihat bagian F2 di `source/backend/api/openapi.yaml`.

### 5g. F2 lanjutan: reimbursement, laporan, 1721-A1, klien & tugas, email

- **Reimbursement**: web `/reports` (bagian Reimbursement) atau mobile menu Reimbursement. Endpoint: `GET/POST /api/v1/reimbursements`, `POST /api/v1/reimbursements/{id}/approve|reject`, `GET/POST /api/mobile/v1/me/reimbursements`. Reimbursement `approved` dengan `paid_run_id` kosong dan tanggal pengeluaran di periode run ikut dihitung sebagai pendapatan (`RMB`) saat hitung payroll bulanan; saat finalisasi ditandai lunas (`paid_run_id`).
- **Laporan payroll** (web `/reports`, hanya run final): `GET /api/v1/payroll-reports/{summary|departments|pph21|pph21-withholders|overtime|cash-advances|reimbursements|cost|bpjs}?year=YYYY`, tambahkan `&format=csv`, `&format=xlsx`, atau `&format=pdf` (lembar cetak A4 mendatar berkop perusahaan, kolom rupiah terformat).
- **1721-A1**: `GET /api/v1/payroll-a1?year=YYYY` (daftar + perhitungan; nomor kosong bila belum terbit), `POST /api/v1/payroll-a1/issue` (menerbitkan nomor `A1/<tahun>/<urut>` untuk karyawan yang belum punya), `GET /api/v1/payroll-a1/csv?year=YYYY`, `GET /api/v1/payroll-a1/pdf?year=YYYY&employee_id=...` (409 `HR-PAY-008` bila nomor belum terbit). Perhitungan: bruto setahun (semua run final termasuk THR) − biaya jabatan 5% maks Rp 6 jt − PTKP, PKP dibulatkan ke bawah ribuan, tarif Pasal 17; PPh dipotong diambil dari akumulasi PPh 21 payroll. YTD Desember menghitung semua run final bulan sebelumnya termasuk THR, serta THR yang sudah final di bulan Desember.
- **Pembulatan pajak**: PPh 21 TER dan Pasal 17 dibulatkan ke bawah dalam rupiah penuh (bukan ke rupiah terdekat).
- **Klien & tugas**: web `/tasks`. Endpoint: `GET/POST /api/v1/clients`, `GET/POST /api/v1/tasks`, `PUT /api/v1/tasks/{id}` (izin modul `attendance`). Body `POST /api/v1/time-entries` menerima `task_id` dan `client_id` opsional; bila `task_id` diisi tanpa `task`, judul tugas dipakai otomatis.
- **Email (SMTP)**: diatur lewat `SMTP_ADDR` dan `MAIL_FROM` di `.env` (dev: Mailpit `localhost:1027`, UI `http://127.0.0.1:8027`). Email dikirim (best-effort) saat pengajuan cuti atau reimbursement diputuskan. Bila `SMTP_ADDR` kosong, pengiriman dimatikan tanpa menggagalkan aksi. Push FCM/APNs belum ada (butuh provider + kredensial).

## 5f. IAS tiruan untuk uji jurnal

`cmd/mock-ias` menjalankan server IAS tiruan di memori (tanda tangan HMAC klien diverifikasi, jurnal draf idempoten per `source`/`ref`, nominal sen). Jalankan di dua terminal dari `source/backend`:

```bash
go run ./cmd/mock-ias -addr 127.0.0.1:8099 -key sk_mock_local -secret ss_mock_local \
  -webhook-url http://127.0.0.1:8084/api/integrations/ias/webhook -webhook-secret whsec_mock_local

IAS_BASE_URL=http://127.0.0.1:8099 IAS_API_KEY_ID=sk_mock_local IAS_API_SECRET=ss_mock_local \
IAS_WEBHOOK_SECRET=whsec_mock_local go run ./cmd/api
```

Uji nyata lokal (2026-12-20): memakai IAS lokal `http://127.0.0.1:8083` dan perusahaan uji `PT Uji W5`. Klien HR kini mengirim/membaca nominal sebagai string desimal rupiah; IAS juga perlu menerima `ref` berisi `/` (handler men-decode path). Run `3dc7fed9-...` (Des 2026 bulanan) terkirim sebagai draf `PAYROLL/2026-12/RUN-001` dan setelah diposting di IAS menjadi `JU/2026/0006`.

Uji webhook IAS→HR dengan mock (2026-12-20): isi `IAS_WEBHOOK_SECRET` di `.env` (mis. `openssl rand -hex 24`), jalankan `mock-ias` dengan `-webhook-secret` bernilai sama dan `-webhook-url http://127.0.0.1:8084/api/integrations/ias/webhook`. Setelah `post-to-ias`, panggil `/_mock/journals/eraya_hr/<ref>/post` → `ias_status` menjadi `posted` + `ias_number` terisi; `.../reverse` → `reversed`. Permintaan dengan tanda tangan salah → 401 `HR-IAS-005`. Webhook IAS nyata→HR masih butuh endpoint HTTPS publik (IAS memblokir IP privat).

Penerima webhook (migrasi `0012_webhook_inbox`):
- Idempoten per `X-Siak-Delivery` (disimpan di tabel `webhook_inbox`, retensi 30 hari); delivery ganda dijawab 200 `{received:true, duplicate:true}` tanpa mengubah data. Bila header tidak ada, dipakai sidik SHA-256 body.
- Event `ping` dijawab 200 `{received:true, event:"ping"}` tanpa menyentuh DB.
- Inbox dan update `payroll_runs` berjalan dalam satu transaksi; bila gagal, transaksi batal dan IAS bisa mencoba ulang.
- `webhook_inbox` hanya diakses koneksi pemilik (`DATABASE_OWNER_URL`); role aplikasi tidak punya akses (RLS tanpa policy).

Checklist webhook IAS nyata (staging/produksi):
1. Pasang API di alamat HTTPS publik, mis. `https://hr.erayadigital.co.id` (reverse proxy Caddy/Nginx → API `:8084`; TLS otomatis di Caddy). Pastikan `POST https://<domain>/api/integrations/ias/webhook` bisa diakses dari internet.
2. Isi `IAS_WEBHOOK_SECRET` di env server (nilai dari IAS saat mendaftarkan webhook). Restart API.
3. Jika domain staging belum ada, buat tunnel sementara: `cloudflared tunnel --url http://127.0.0.1:8084`, pakai URL `https://<acak>.trycloudflare.com/api/integrations/ias/webhook` di IAS.
4. Di IAS: **Pengaturan → API → Webhook → Tambah**. URL: `https://<domain>/api/integrations/ias/webhook`. Event minimal: `journal.posted`, `journal.reversed`, `ping`. Simpan.
5. Salin secret webhook IAS (`whsec_...`) ke `IAS_WEBHOOK_SECRET`, lalu restart API dan tekan **Test** di IAS. Hasil benar: log API mencatat `payroll webhook event=ping`, dan respons IAS 200.
6. Uji nyata: kirim payroll ke IAS → posting jurnal di IAS → status run di HR berubah menjadi `posted` dengan nomor jurnal. Jika gagal, cek **Log pengiriman** di IAS.
7. Jangan pakai tunnel sementara untuk produksi; pakai domain tetap agar URL webhook tidak berubah.

Alur uji: buat run → hitung → finalisasi → "Kirim ke IAS" (`post-to-ias`), lalu simulasikan IAS memposting/membalik jurnal:

```bash
# url-encode ref, mis. PAYROLL/2026-11/RUN-001 -> PAYROLL%2F2026-11%2FRUN-001
curl -X POST http://127.0.0.1:8099/_mock/journals/eraya_hr/PAYROLL%2F2026-11%2FRUN-001/post
curl -X POST http://127.0.0.1:8099/_mock/journals/eraya_hr/PAYROLL%2F2026-11%2FRUN-001/reverse
```

Mock mengirim webhook bertanda tangan ke API sehingga `ias_status` berubah menjadi `posted`/`reversed`. `refresh-ias` juga bisa dipakai untuk polling `GET /api/v1/journals/{source}/{ref}`. Jurnal yang diposting dengan take home pay terpotong nol (data lama) menambah baris debit piutang karyawan agar tetap seimbang.

Catatan F1: `GET /api/v1/leave-balances` menerima `year=YYYY` (opsional); cuti lintas tahun dihitung per porsi tahun kalender. Pratinjau impor CSV (`dry_run`) menandai duplikat terhadap database dan di dalam CSV.

## 5h. REST API eksternal (HMAC) & dokumentasi

- Buat kredensial di web `/settings/api` (izin `settings:edit`); Key ID `hk_…` + secret `hs_…` (secret tampil sekali).
- Dokumentasi publik: `http://127.0.0.1:5204/developers` (playground tanda tangan + contoh kode 6 bahasa).
- Butuh Redis (nonce & batas per menit). Redis mati → `/api/ext/v1` menjawab 503 `HR-EXT-012`.
- Cek cepat: `GET /api/ext/v1/ping` dengan contoh cURL di halaman dokumentasi (butuh `curl` + `openssl`).

## 6. Worker

```bash
go run ./cmd/worker
```

Tiap 5 menit per perusahaan: presensi pulang otomatis dan pengiriman ulang akses/logout yang belum diterima IAS (butuh `SECRET_KEY`, `WEB_BASE_URL`, dan `IAS_*` yang sama dengan API). Harian: pengingat kontrak dan carry-over cuti. Ekspor dan payroll async menyusul.

## 7. Tes & gerbang CI

```bash
cd source/backend
go vet ./...
go build ./...
go test ./...
```

Uji RLS butuh database dan role `eraya_hr_app`. Contoh (bash):

```bash
TEST_DATABASE_URL='postgres://eraya_hr_app:eraya_hr_app_dev@localhost:5441/eraya_hr?sslmode=disable' \
TEST_DATABASE_OWNER_URL='postgres://eraya_hr:eraya_hr_dev@localhost:5441/eraya_hr?sslmode=disable' \
go test ./internal/db/ -run TestRLS -v
```

Gerbang tunggal dari root repo:

```bash
powershell.exe -NoProfile -ExecutionPolicy Bypass -File scripts/ci.ps1
```

## Port dev

| Layanan | Port |
|---|---|
| API Go | 8084 |
| PostgreSQL | 5441 |
| Redis | 6391 |
| Web (nanti) | 5204 |

## Masalah umum

- `role eraya_hr_app missing`: volume Postgres dibuat sebelum `initdb/01-roles.sh` ada. Jalankan `docker compose down -v` lalu `up -d` lagi (data dev hilang).
- `SECRET_KEY must be 32 bytes`: isi `SECRET_KEY` dengan hasil `openssl rand -base64 32`.
- `readyz` 503: cek Postgres/Redis hidup dan migrasi sudah terpasang; detail ada di log API.
