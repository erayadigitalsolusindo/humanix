# Eraya HR — Panduan Agen & Kontributor

> Pintu masuk ringkas. Bahasa komunikasi dan komentar: **Indonesia**; nama variabel, tabel, API, dan kode error: **Inggris**. Produk: HR + absensi + penggajian, terhubung ke IAS (SIAK Accounting).

## Peta dokumen

| Berkas | Isi |
|---|---|
| `workspace/PRD-ERAYA-HR.md` | PRD induk (fitur, integrasi IAS, arsitektur, roadmap, risiko) |
| `workspace/RENCANA-REPO-ERAYA-HR.md` | Rencana monorepo, struktur folder, konvensi, peta fase F0–F4 |
| `workspace/PERBANDINGAN-OPSI-ABSENSI-WAJAH.md` | Opsi absensi wajah, lisensi model, spesifikasi pilot gratis |
| `workspace/ADR/` | Architecture Decision Records (keputusan yang mengikat) |
| `docs/DEV-ENV.md` | Cara menjalankan dev (Docker, migrasi, bootstrap, API) |

## Status saat ini (F2 MVP)

- Ada: `source/backend` (Go) — config, db + migrasi 0001–0004, platform, auth (akun lokal + Eraya SSO OIDC/PKCE + daftar/cabut sesi perangkat), directory, rbac, activity, integration/ias (klien HMAC + tes koneksi), `cmd/api`, `cmd/migrate`, `cmd/worker`, `cmd/bootstrap`.
- Ada: `source/web` (SvelteKit + Tailwind v4, SPA) — login akun HR, tombol Eraya SSO, dasbor, karyawan, organisasi, rekap kehadiran, cuti & izin, **payroll** (`/payroll`: run, pratinjau, finalisasi, kirim ke IAS, gaji karyawan, komponen, lembur, kasbon, mapping akun, unduh slip PDF), anggota & peran, tes koneksi IAS.
- Ada: `source/mobile` (Flutter) — login akun HR + Eraya SSO (browser), beranda profil, presensi GPS+selfie (geolocator + image_picker), riwayat kehadiran, cuti & izin (saldo, ajukan, riwayat), slip gaji ESS, daftar perangkat/sesi + cabut sesi. Catatan build Android: `android/gradle.properties` memakai `kotlin.incremental=false` + `kotlin.compiler.execution.strategy=in-process` untuk menghindari galat cache Kotlin daemon di mesin dev ini.
- Ada: F1 dasar — migrasi 0005–0008 (karyawan & kontrak, lokasi presensi/hari libur/presensi/koreksi, jenis & pengajuan cuti, time tracker), modul `org`, `employee` (impor CSV), `attendance` (presensi mobile GPS+selfie+geofence, rekap, koreksi, time tracker), `leave`, `dashboard`; halaman web `/employees`, `/org`, `/attendance`, `/leave`; layar mobile Presensi, Riwayat, Cuti & Izin.
- Ada: F2 MVP — migrasi `0009_payroll` (komponen gaji, gaji karyawan, run/item/slip, lembur, kasbon, mapping akun IAS; semua RLS + tes), migrasi `0010_ias_credentials` (kredensial IAS per perusahaan, secret AES-256-GCM; RLS + tes), `0011_f2_completion` (reimbursement, klien/tugas + tautan time tracker, nomor 1721-A1; RLS + tes), modul `payroll`: komponen gaji, gaji karyawan, lembur (1,5x/2x, upah sejam = gaji pokok/173), kasbon + cicilan otomatis, **reimbursement** (ajukan → setujui → masuk payroll bulan berikutnya sesuai tanggal pengeluaran, ditandai lunas saat finalisasi, endpoint web + ESS mobile), payroll bulanan (potongan alpa dari absensi + cuti approved, lembur, kasbon, reimbursement), THR proporsional masa kerja, PPh 21 TER PP 58/2023 (125 lapis, teruji terhadap contoh PMK 168/2023) untuk Jan–Nov + Pasal 17 untuk Desember, finalisasi + nomor slip, slip PDF (fpdf), **laporan payroll** (ringkasan, per departemen, rekap PPh 21, rekap lembur, rekap kasbon, biaya tenaga kerja per bulan; JSON + ekspor CSV), **bukti potong 1721-A1** (nomor `A1/<tahun>/<urut>`, PDF, CSV), kirim jurnal draf ke IAS (`POST /api/v1/journals`, HMAC) + polling status + webhook HMAC (`/api/integrations/ias/webhook`); modul `tracker` (klien, tugas berstatus/tenggat) + time tracker bisa ditautkan ke tugas; modul `notify` (email SMTP untuk keputusan cuti & reimbursement, env `SMTP_ADDR`/`MAIL_FROM`); form kredensial IAS di web `/settings/ias` (`GET/PUT/DELETE /api/v1/integration/ias`, fallback ke env); halaman web `/payroll`, `/reports`, `/tasks`; layar mobile Slip Gaji + Reimbursement; token mobile disimpan terenkripsi (`flutter_secure_storage`).
- Ada: jurnal IAS diuji end-to-end dengan IAS tiruan (`cmd/mock-ias`) dan dengan IAS nyata lokal (API `http://127.0.0.1:8083`, perusahaan uji `PT Uji W5`): kirim draf, polling status, posting lewat IAS, nomor `JU/2026/0006`. Temuan dan perbaikan: nominal IAS adalah string desimal rupiah (bukan sen integer) dan path `ref` berisi `/` perlu di-decode di IAS. Webhook IAS→HR diuji lokal dengan `cmd/mock-ias` menembak API (`journal.posted` → `posted`, `journal.reversed` → `reversed`, tanda tangan salah → 401). Webhook IAS nyata→HR masih belum diuji karena butuh endpoint HTTPS publik; `IAS_WEBHOOK_SECRET` wajib diisi (bila kosong webhook menjawab 503 `HR-IAS-004`).
- Ada: F3 BPJS (inti) — migrasi `0013_bpjs` (`bpjs_settings` per perusahaan: tarif JKK, batas upah Kesehatan 12 jt & JP default 10.547.400; kolom `payroll_items.bpjs_company/bpjs_premium/pension_deduction`). Kepesertaan = nomor BPJS terisi di data karyawan; dasar upah = komponen pendapatan tetap. Potongan karyawan (Kes 1%, JHT 2%, JP 1%) ber-kind `bpjs`; porsi perusahaan (Kes 4%, JHT 3,7%, JKK, JKM 0,3%, JP 2%) ber-kind `bpjs_company` (tidak memotong gaji). PPh 21: premi JKK+JKM+Kes perusahaan menambah bruto (TER & A1), JHT+JP karyawan mengurangi neto (Desember & A1). Jurnal IAS: mapping `expense_bpjs` + `payable_bpjs`. Endpoint `GET/PUT /api/v1/payroll/bpjs-settings`, laporan `payroll-reports/bpjs`; tab BPJS di web `/payroll`, rekap di `/reports`; slip PDF/mobile menampilkan porsi perusahaan terpisah.
- Belum ada: webhook IAS nyata→HR (butuh HTTPS publik), notifikasi push FCM/APNs (butuh provider + kredensial), ekspor Excel `.xlsx` (saat ini CSV), BPJS lanjutan (dasar upah minimum UMK, iuran anggota keluarga tambahan, batas usia JP, JKP), absensi wajah/offline (F3).
- Migrasi: F0 `0001`–`0004`; F1 `0005_employees`, `0006_attendance`, `0007_leave`, `0008_time_tracker`; F2 `0009_payroll`, `0010_ias_credentials`, `0011_f2_completion`, `0012_webhook_inbox`; F3 `0013_bpjs` (semua tabel bertenant + RLS, diuji di `rls_test.go`).

## Perintah penting

```bash
# dari source/backend
go build ./...
go vet ./...
go test ./...                                  # rls_test di-skip bila TEST_DATABASE_URL kosong

# dev database (dari source/deploy)
docker compose -f docker-compose.dev.yml up -d

# migrasi, akun pemilik pertama, lalu API
go run ./cmd/migrate
go run ./cmd/bootstrap -email owner@contoh.id -password 'Rahasia123!' -name 'Pemilik' -org 'Yayasan Contoh' -company 'RS Contoh'
go run ./cmd/api

# web (dari source/web)
bun run dev                                    # http://127.0.0.1:5204
bun run check && bun run build

# mobile (dari source/mobile)
flutter analyze && flutter test
flutter run --dart-define=API_BASE_URL=http://10.0.2.2:8084

# gerbang lengkap (dari root repo)
powershell.exe -NoProfile -ExecutionPolicy Bypass -File scripts/ci.ps1
```

## Keputusan terkunci

- **Monorepo** `eraya_hr`: `workspace/` (dokumen), `docs/`, `scripts/`, `source/backend`, `source/web`, `source/mobile`, `source/deploy`.
- Backend: Go (chi, pgx/v5, goose, slog, go-redis), **PostgreSQL 16 + RLS per `company_id`**, Redis. Module Go: `eraya-hr/backend`.
- Web: SvelteKit 3 + Tailwind v4 + Vite (SPA, `ssr=false`). Konfigurasi di `vite.config.ts` (SvelteKit 3 tidak memakai `svelte.config.js`). Alias `#lib/*` (subpath import) dipetakan lewat `imports` di `package.json` + `paths` di `tsconfig.json`. Mobile: Flutter + plugin `face_attendance` (menyusul F3).
- Eraya HR = sumber data karyawan/absensi/payroll; IAS = buku besar/pajak. Jurnal payroll dikirim sebagai **draf** ke `POST /api/v1/journals` dengan `source = eraya_hr`.
- Absensi wajah: on-device, model berlisensi Apache-2.0 (SFace/AuraFace); verifikasi ulang di server; tanpa LLM, tanpa AWS wajib.
- Peran sistem: `owner`, `admin_hr`, `payroll_staff`, `manager`, `employee`, `auditor` (katalog modul × aksi di `internal/rbac`).

## Konvensi wajib

- `company_id` dan user **selalu dari token di server**, bukan dari body/query.
- Dua jenis tabel: **bertenant** (`company_id uuid NOT NULL`, `ENABLE ROW LEVEL SECURITY`, policy `company_id = NULLIF(current_setting('app.company_id', true), '')::uuid`, diakses lewat `db.WithCompany`) dan **direktori** (`accounts`, `account_identities`, `organizations`, `companies`, `memberships`, `company_members`, `auth_sessions`: tanpa RLS, wajib difilter di service).
- Aplikasi konek sebagai `eraya_hr_app` (non-owner); migrasi sebagai pemilik (`DATABASE_OWNER_URL`). Tanpa `DATABASE_OWNER_URL`, RLS tidak bisa diuji.
- Migrasi goose **append-only** di `internal/db/migrations`; jangan ubah migrasi yang sudah dirilis. Tabel tenant baru wajib punya policy RLS + uji di `internal/db/rls_test.go`.
- Pola modul: `model.go` (tipe + validasi), `repo.go`/SQL, `service.go` (aturan bisnis), `http.go` (hanya terima input → panggil service → tulis respons), `*_test.go`. Modul tidak mengimpor tabel modul lain langsung.
- Kontrak API ditulis di `source/backend/api/openapi.yaml` sebelum endpoint dibuat.
- Uang selalu `bigint` rupiah; persen `numeric`; waktu `timestamptz` UTC, tampilan `Asia/Jakarta` (`internal/platform/clock`).
- Respons galat seragam: `{"error":{"code":"HR-<MODUL>-<NNN>","message":"...","details":{...}}}`. Pesan untuk pengguna berbahasa Indonesia.
- Mutasi penting menulis `activity_log` lewat `activity.Log` di transaksi yang sama. `activity_log` hanya INSERT/SELECT.
- Job lambat (ekspor, hitung payroll, retry webhook, pengingat) lewat `cmd/worker`, bukan handler HTTP.
- Secret hanya di `.env`/server env. `.env.example` di commit, `.env` tidak. Jangan pernah mencatat token, wajah, embedding, atau GPS mentah di log.
- Data biometrik: hanya untuk presensi, butuh persetujuan karyawan, templat terenkripsi, hapus saat keluar (UU PDP).
- Tes yang butuh PostgreSQL di-skip bila env tes kosong; jangan menganggap tes yang di-skip sebagai bukti RLS benar.

## Peta folder

```text
workspace/          dokumen (PRD, rencana repo, perbandingan wajah, ADR)
docs/               panduan operasional
scripts/            ci.ps1 (gerbang tunggal) dan skrip bantu
source/backend/     API Go (cmd/api, cmd/migrate, cmd/worker, cmd/bootstrap, internal/*, api/openapi.yaml)
source/web/         admin SvelteKit (login, dasbor F0, anggota & peran, integrasi IAS)
source/mobile/      aplikasi Flutter (login, beranda, daftar perangkat) + plugin face_attendance (F3)
source/deploy/      docker-compose.dev.yml, initdb, Dockerfile, nginx
```

## Hal yang perlu diputuskan sebelum rilis pilot

1. Domain produksi (`hr.erayadigital.co.id`) dan server/VPS.
2. HTTPS publik untuk webhook IAS (wajib; IAS memblokir IP privat).
3. Model embedding & anti-spoof final (cek lisensi komersial; lihat dokumen perbandingan).
4. Provider push notification (FCM + APNs) dan SMTP.
