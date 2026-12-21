# Rencana Repo — Eraya HR

> Dokumen pendamping `PRD-ERAYA-HR.md` (§6 Arsitektur, §7 Roadmap).
> Status: usulan v0.1 (Des 2026). Repo belum dibuat; dokumen ini menjadi acuan saat `git init`.
> Prinsip utama: **ikuti pola repo IAS (Intelligent Accounting System)** agar tim yang sama bisa memelihara keduanya dengan mudah.

---

## 1. Ringkasan keputusan

| Hal | Keputusan | Alasan |
|---|---|---|
| Bentuk repo | **Monorepo** `eraya_hr` (satu repo, banyak aplikasi) | Sama seperti IAS (`source/backend`, `source/web`, `source/deploy`); kontrak API & tipe bisa berubah bersamaan |
| Backend | Go (chi, pgx/v5, goose, slog) | Sama dengan IAS; pola RLS, auth, RBAC, HMAC, webhook bisa disalin |
| Database | PostgreSQL 16 + RLS per `company_id`; Redis | Sama dengan IAS; isolasi tenant terbukti |
| Web admin | SvelteKit SPA + Tailwind v4 + bits-ui + TanStack Query + zod | Sama dengan IAS |
| Mobile | **Flutter** (Android + iOS), plugin native Kotlin/Swift untuk kamera & wajah | Diputuskan di PRD §6.4 |
| Struktur | `workspace/` (dokumen), `source/backend`, `source/web`, `source/mobile`, `source/deploy`, `scripts/`, `docs/` | Cermin IAS |
| Bahasa kode | Go, TypeScript, Dart/Kotlin/Swift; nama variabel/tabel/API **Inggris**, UI & komentar **Indonesia** | Konsisten dengan IAS |
| CI | `scripts/ci.ps1` (lint + typecheck + test + build) dijalankan lokal & CI | Sama dengan IAS |

---

## 2. Pohon direktori (target akhir F4)

```
eraya_hr/
├─ AGENTS.md                      # aturan singkat untuk agen & kontributor (peta repo, perintah, konvensi)
├─ README.md                      # ringkasan produk, cara menjalankan dev
├─ .gitignore
├─ .editorconfig
├─ workspace/                     # DOKUMEN (bukan kode)
│  ├─ PRD-ERAYA-HR.md
│  ├─ RENCANA-REPO-ERAYA-HR.md    # dokumen ini
│  ├─ PERBANDINGAN-OPSI-ABSENSI-WAJAH.md
│  └─ ADR/                        # Architecture Decision Records
│     ├─ 0001-monorepo-dan-stack.md
│     ├─ 0002-pilihan-framework-mobile.md
│     └─ 0003-absensi-wajah-on-device.md
├─ docs/                          # panduan operasional (seperti IAS)
│  ├─ DEV-ENV.md                  # setup lokal (Postgres, Redis, env, seed)
│  ├─ PANDUAN-PENGGUNA.md         # panduan HR & karyawan
│  ├─ INTEGRASI-IAS.md            # konfigurasi kunci API, mapping akun, webhook, troubleshooting
│  ├─ RILIS-KANDIDAT.md
│  └─ UJI-SKALA.md
├─ scripts/
│  ├─ ci.ps1                      # gerbang tunggal: lint, test, build backend+web+mobile
│  ├─ seed-demo.mjs               # data demo (1 perusahaan, 20 karyawan, 1x payroll)
│  ├─ backup.ps1 / restore-test.ps1
│  └─ dev.ps1                     # jalankan backend+web+db via docker compose
├─ source/
│  ├─ backend/
│  ├─ web/
│  ├─ mobile/
│  └─ deploy/
└─ .github/workflows/ci.yml       # memanggil scripts/ci.ps1 (opsional, bisa juga GitLab/Aapanel)
```

---

## 3. Backend (`source/backend`)

### 3.1 Struktur

```
source/backend/
├─ go.mod                         # module: github.com/eraya/eraya-hr/backend (sesuaikan)
├─ api/
│  └─ openapi.yaml                # kontrak API (sumber kebenaran untuk web & mobile)
├─ cmd/
│  ├─ api/main.go                 # server HTTP (chi) saja; tidak menjalankan job berat
│  ├─ worker/main.go              # job latar: ekspor async, hitung payroll, retry webhook, pengingat
│  ├─ migrate/main.go             # jalankan goose up/down/status
│  ├─ apidocs/main.go             # generator OpenAPI (opsional, seperti IAS)
│  └─ loadtest/main.go            # uji beban absensi (jam masuk serentak)
├─ internal/
│  ├─ config/config.go            # baca env, validasi wajib saat start
│  ├─ db/
│  │  ├─ db.go                    # pool pgx, helper WithTenant(tx, companyID) → set_config RLS
│  │  ├─ rls_test.go              # uji isolasi tenant (wajib untuk setiap tabel baru)
│  │  └─ migrations/
│  │     ├─ 0001_extensions.sql
│  │     ├─ 0002_directory.sql        # accounts, sessions, organizations, companies, memberships
│  │     ├─ 0003_rbac.sql
│  │     ├─ 0004_org_structure.sql    # branches, departments, positions, shifts
│  │     ├─ 0005_employees.sql
│  │     ├─ 0006_attendance.sql
│  │     ├─ 0007_leave.sql
│  │     ├─ 0008_payroll.sql
│  │     ├─ 0009_integration_ias.sql
│  │     ├─ 0010_notifications.sql
│  │     └─ 0011_audit.sql
│  ├─ platform/                   # utilitas lintas modul (tanpa domain)
│  │  ├─ httpx/                   # respons JSON, error envelope, request id, pagination
│  │  ├─ crypto/                  # Seal/Open (AES-GCM), hash token, enkripsi kolom sensitif
│  │  ├─ money/                   # uang = int64 rupiah, format/parse
│  │  ├─ clock/                   # waktu UTC di DB, konversi zona Asia/Jakarta di tepi
│  │  └─ validate/                # helper validasi input + zod-like error map
│  ├─ auth/                       # login lokal (argon2id), sesi, Eraya SSO (OIDC+PKCE), RBAC, middleware
│  ├─ directory/                  # akun, organisasi, perusahaan, keanggotaan, undangan
│  ├─ org/                        # cabang, departemen (pohon), jabatan, shift, hari libur
│  ├─ employee/                   # karyawan, kontrak, dokumen, tanggungan, rekening, komponen gaji
│  ├─ attendance/                 # absensi, geofence, koreksi, lembur, enrollment wajah, verifikasi
│  ├─ leave/                      # saldo cuti, pengajuan cuti/izin, reimbursement
│  ├─ payroll/                    # periode, run, komponen, PPh 21 TER, BPJS, THR, slip, kasbon
│  ├─ approval/                   # alur persetujuan (1 tingkat & bertingkat)
│  ├─ tracker/                    # time tracker, klien, tugas
│  ├─ integration/
│  │  ├─ ias/                     # klien API IAS: HMAC, retry, mapping akun, kirim jurnal, cek status
│  │  ├─ webhook/                 # handler webhook masuk IAS (verifikasi tanda tangan, inbox idempoten)
│  │  └─ sso/                     # verifikasi token OIDC Eraya SSO
│  ├─ notify/                     # email (SMTP), push (FCM/APNs), template pesan
│  ├─ activity/                   # log aktivitas append-only + audit payroll
│  └─ report/                     # rekap absensi, laporan payroll, ekspor CSV/XLSX
├─ deploy/                        # (lihat §6) Dockerfile & compose khusus backend
└─ sql/                          # query kompleks (.sql) bila tidak ditulis inline di Go
```

### 3.2 Aturan modul backend
- Satu modul = satu domain. Modul **tidak** mengimpor tabel modul lain secara langsung; komunikasi lewat fungsi service atau query read-only yang disepakati.
- Pola per modul: `model.go` (tipe + validasi), `repo.go` (SQL pgx), `service.go` (aturan bisnis), `http.go` (rute chi, hanya terima input → panggil service → tulis respons), `*_test.go`.
- **Kontrak dulu**: setiap endpoint baru ditulis di `api/openapi.yaml` sebelum dibuat; web & mobile mengikuti kontrak itu, sehingga perubahan API terlihat di satu tempat.
- Modul baru cukup dibuat folder baru di `internal/<nama>/` + migrasi baru; tidak perlu mengubah `cmd/` atau modul lain selain titik sambungnya di router.
- **Semua query data tenant** berjalan di dalam transaksi yang sudah memanggil `set_config('app.company_id', ..., true)`; tabel direktori (`accounts`, `organizations`, `companies`, `memberships`) tanpa RLS dan dijaga service.
- Migrasi **append-only** dengan goose. Jangan ubah migrasi yang sudah dirilis; buat migrasi baru.
- Uang selalu `bigint` rupiah; persen/diskon pakai `numeric`; waktu `timestamptz` UTC.
- Semua endpoint admin di `/api/v1/...`; endpoint mobile di `/api/mobile/v1/...`; webhook di `/api/integrations/ias/webhook`.
- Respons galat seragam: `{ "error": { "code": "...", "message": "...", "details": {...} } }`.
- Setiap mutasi penting menulis `activity_log` (siapa, kapan, entitas, sebelum/sesudah bila perlu).
- Idempotensi: header `Idempotency-Key` untuk kirim presensi, finalisasi payroll, kirim jurnal IAS.
- Pekerjaan lambat (ekspor besar, hitung payroll massal, retry webhook, pengingat) lewat `cmd/worker` + antrean Redis/Postgres, bukan di handler HTTP.

### 3.3 Rute inti (ringkas, detail di PRD §4)

| Area | Endpoint contoh |
|---|---|
| Auth | `POST /api/v1/auth/login`, `POST /api/v1/auth/refresh`, `GET /api/v1/auth/sso/callback` |
| Direktori | `GET/POST /api/v1/companies`, `/api/v1/members`, `/api/v1/roles` |
| Karyawan | `GET/POST /api/v1/employees`, `GET /api/v1/employees/{id}` |
| Absensi | `POST /api/mobile/v1/attendance/check-in`, `/check-out`, `POST /api/mobile/v1/face/enroll`, `GET /api/v1/attendance`, `POST /api/v1/attendance/{id}/correction` |
| Cuti/Izin | `POST /api/v1/leave-requests`, `POST /api/v1/leave-requests/{id}/approve` |
| Payroll | `POST /api/v1/payroll-runs`, `POST /api/v1/payroll-runs/{id}/calculate`, `/finalize`, `/payslips` |
| Integrasi IAS | `GET/PUT /api/v1/integration/ias`, `POST /api/v1/integration/ias/test`, `POST /api/v1/payroll-runs/{id}/post-to-ias` |
| Webhook masuk | `POST /api/integrations/ias/webhook` |
| Mobile ESS | `GET /api/mobile/v1/me`, `/my/attendance`, `/my/payslips`, `/my/leave-balances` |

---

## 4. Web admin (`source/web`)

```
source/web/
├─ package.json                  # bun (seperti IAS)
├─ vite.config.ts
├─ tsconfig.json
├─ tailwind.config / app.css     # Tailwind v4
└─ src/
   ├─ app.html
   ├─ app.d.ts / app.css
   ├─ hooks.server.ts            # (bila perlu) sesi & CSP
   ├─ lib/
   │  ├─ api/                    # klien fetch + tipe respons + error map
   │  ├─ auth/                   # guard rute, simpan sesi, refresh token
   │  ├─ components/             # bits-ui: DataTable, Dialog, Sheet, Form fields, Toast
   │  ├─ payroll/                # formatter angka, kalkulator pratinjau slip (sama dengan backend)
   │  ├─ i18n/                   # id (sumber), en
   │  └─ stores/
   └─ routes/
      ├─ +layout.ts              # guard sesi
      ├─ login/
      ├─ (app)/
      │  ├─ dashboard/
      │  ├─ employees/           # daftar, detail (tab: profil, kontrak, dokumen, gaji, presensi)
      │  ├─ org/                 # cabang, departemen, jabatan, shift, libur
      │  ├─ attendance/          # rekap, koreksi, geofence, enrollment wajah
      │  ├─ leave/               # pengajuan, saldo cuti
      │  ├─ overtime/
      │  ├─ payroll/             # periode, run, kalkulasi, pratinjau, finalisasi, slip
      │  ├─ loans/               # kasbon
      │  ├─ reimbursements/
      │  ├─ approvals/
      │  ├─ reports/
      │  └─ settings/
      │     ├─ users/            # anggota, peran, RBAC
      │     ├─ payroll-components/
      │     ├─ tax/              # TER PPh 21, status verifikasi
      │     ├─ bpjs/
      │     ├─ subscription/     # paket & fitur aktif
      │     └─ integration/ias/  # kunci API (masked), mapping akun, test koneksi, log sinkron
      └─ +error.svelte
```

Aturan web:
- Semua panggilan API lewat `lib/api`; tidak ada `fetch` langsung di komponen.
- Satu folder `routes/<fitur>` = satu fitur lengkap (halaman + komponen lokal + query). Komponen yang dipakai ≥2 fitur naik ke `lib/components`.
- Data berat (rekap absensi, payroll run besar) memakai paginasi server; ekspor dibuat async di backend.
- Tidak menyimpan secret IAS di local storage; form kunci API hanya kirim sekali dan tampilkan `key_id`/prefix.
- i18n mulai `id` + `en`; struktur siap 5 bahasa seperti IAS bila diminta.

---

## 5. Mobile (`source/mobile`) — Flutter

Satu aplikasi (Android + iOS) untuk presensi & ESS. Bagian berat kamera/wajah di plugin native sendiri.

```
source/mobile/
├─ pubspec.yaml
├─ lib/
│  ├─ main.dart
│  ├─ app.dart                   # router (go_router), tema, locale id
│  ├─ core/
│  │  ├─ config/                 # base URL per flavor (dev/staging/prod)
│  │  ├─ network/                # dio: interceptor token, refresh, retry, idempotency key
│  │  ├─ storage/                # flutter_secure_storage (token), Isar/SQLCipher (antrean offline)
│  │  ├─ device/                 # info perangkat, Play Integrity/App Attest, cek root/jailbreak, mock location
│  │  ├─ location/               # geolocator, foreground task untuk live tracking (F4)
│  │  └─ ui/                     # komponen bersama: tombol, kartu, status chip
│  ├─ features/
│  │  ├─ auth/                   # login HR, login Eraya SSO (Custom Tabs / ASWebAuthenticationSession), daftar perangkat
│  │  ├─ home/                   # status hari ini, tombol presensi, ringkasan jam kerja
│  │  ├─ attendance/
│  │  │  ├─ camera/              # layar kamera + overlay panduan wajah
│  │  │  ├─ liveness/            # tantangan gerak acak (kedip, senyum, toleh kiri/kanan)
│  │  │  ├─ verify/              # panggil plugin wajah, ambang, hasil
│  │  │  ├─ geofence/            # cek radius lokasi, tolak mock location
│  │  │  ├─ offline_queue/       # simpan bukti presensi terenkripsi, unggah saat online
│  │  │  └─ history/             # riwayat & koreksi
│  │  ├─ ess/
│  │  │  ├─ leave/               # cuti & izin, saldo
│  │  │  ├─ overtime/
│  │  │  ├─ cash_advance/
│  │  │  ├─ reimbursement/
│  │  │  ├─ payslip/             # unduh PDF, viewer
│  │  │  └─ profile/
│  │  └─ notifications/          # FCM/APNs, pengingat shift, inbox
│  └─ l10n/                      # id, en (ARB)
├─ packages/
│  └─ face_attendance/           # plugin lokal (path dependency)
│     ├─ lib/                    # API Dart: startEnroll(), startVerify(), LivenessChallenge
│     ├─ android/src/main/kotlin/...   # CameraX + ML Kit + LiteRT + liveness + anti-spoof
│     ├─ ios/                    # AVFoundation + Vision + CoreML + liveness
│     └─ assets/models/
│        ├─ detector/            # BlazeFace/MediaPipe Face Landmarker (~0.2–1.6 MB)
│        ├─ embed/               # model embedding: SFace/AuraFace (Apache-2.0) ~5–37 MB, atau MobileFaceNet (cek lisensi)
│        └─ antispoof/           # model anti-spoof ringan (~1–4 MB, cek lisensi)
├─ android/                      # Gradle, flavor dev/staging/prod, Play Integrity, proguard
├─ ios/                          # Runner, entitlements, App Attest, Info.plist (kamera, lokasi)
├─ test/                         # widget test + uji unit
└─ integration_test/             # skenario presensi (mock kamera/plugin)
```

Aturan mobile:
- Flavor `dev`, `staging`, `prod` dengan applicationId berbeda; model wajah dibundel saat build (bukan unduh runtime) agar bisa offline.
- Plugin `face_attendance` **tidak** memanggil jaringan; hanya mengembalikan embedding, skor liveness, dan metadata kualitas. Pengiriman ke server dilakukan layer `network`.
- Tidak ada log berisi wajah, embedding, token, atau GPS mentah di build rilis.
- Antrean offline terenkripsi; setelah server mengonfirmasi, bukti dihapus sesuai kebijakan retensi.
- Repo menyimpan model **hanya yang lisensinya jelas untuk komersial**; catat sumber & lisensi tiap model di `packages/face_attendance/assets/models/README.md`.

---

## 6. Deploy (`source/deploy`) dan CI

```
source/deploy/
├─ docker-compose.dev.yml         # postgres:16, redis:7, minio (opsional), backend, web
├─ docker-compose.prod.yml        # atau systemd/Aapanel seperti IAS
├─ initdb/                        # skrip inisialisasi role DB & ekstensi
├─ backend.Dockerfile
├─ web.Dockerfile
├─ nginx/                         # reverse proxy: hr.erayadigital.co.id (HTTPS wajib untuk webhook IAS)
└─ staging/
```

- Domain usulan: `hr.erayadigital.co.id` (web + API), mobile memanggil `https://hr.erayadigital.co.id/api/mobile/v1`.
- Webhook IAS **wajib HTTPS publik**; IAS memblokir IP privat. Saat dev, gunakan tunnel HTTPS atau polling status jurnal.
- CI (`scripts/ci.ps1`) tahapan: `gofmt/go vet`, `go test ./...`, `bun run check` + `bun run build`, `flutter analyze` + `flutter test`; build rilis Android/iOS manual/di pipeline terpisah karena butuh signing.
- Rahasia hanya di env/server secret. `.env.example` di commit; `.env` tidak.
- Backup Postgres harian + uji restore berkala (ikuti `scripts/backup.ps1`, `restore-test.ps1` IAS).

---

## 7. Konvensi kerja

- **Branch**: `main` selalu bisa dirilis; fitur `feat/<modul>-<ringkas>`, perbaikan `fix/...`. Tidak push langsung ke `main`.
- **Commit**: `<tipe>: <alasan singkat>` (contoh: `feat(attendance): tambah verifikasi wajah 1:1`).
- **Migrasi**: nomor urut 4 digit, nama snake_case; setiap migrasi tabel tenant baru wajib punya policy RLS + uji di `rls_test.go`.
- **Kode error**: `HR-<MODUL>-<NNN>`; pesan Indonesia + kode stabil untuk mobile.
- **Zona waktu**: simpan UTC; tampilan mengikuti `Asia/Jakarta` (WIB) atau zona perusahaan; periode cuti/payroll potong tanggal lokal.
- **Versi**: API di path `/v1`; rilis produk `0.x` sampai F2, `1.0` saat payroll + IAS siap.
- **AGENTS.md** berisi: peta repo ini, perintah penting, aturan RLS/migrasi, larangan secret & log biometrik, daftar dokumen acuan.
- **Definition of Done** tiap fitur: migrasi + RLS test, endpoint + validasi, UI, izin RBAC, log aktivitas, dokumentasi PRD/panduan diperbarui, `scripts/ci.ps1` hijau.

---

## 8. Peta fase → isi repo

| Fase | Backend | Web | Mobile | Integrasi |
|---|---|---|---|---|
| **F0 Fondasi** | `cmd/api`, `config`, `db` + 0001–0004, `platform`, `auth`, `directory`, RBAC, `activity`, `integration/ias` (kunci + `GET /company`) | kerangka SvelteKit, login, layout, halaman anggota & peran, halaman integrasi IAS (test koneksi) | aplikasi Flutter kosong + login + daftar perangkat | uji koneksi IAS via API key + HMAC |
| **F1 HR inti** | 0005–0007, `org`, `employee`, `attendance` (GPS+selfie, geofence, shift), `leave`, `approval` dasar, `tracker` dasar, `notify` | halaman karyawan, absensi, cuti, shift, libur | kamera selfie + GPS + antrean offline; ESS cuti & riwayat | mapping perusahaan IAS → `company_id` HR |
| **F2 Payroll** | 0008–0009, `payroll` (komponen, TER, lembur, kasbon, THR, slip), pengiriman jurnal ke IAS, inbox webhook, mapping akun | payroll run, pratinjau, finalisasi, slip, mapping akun, log sinkron, status draf/posting | slip PDF & lembur/kasbon di ESS | `POST /api/v1/journals` (draf), webhook status jurnal |
| **F3 BPJS & Elite** | BPJS, A1, reimbursement, approval bertingkat, verifikasi wajah 1:1 + liveness + device binding, absensi offline | enrollment wajah, laporan BPJS/pajak, approval bertingkat | plugin `face_attendance` aktif (Android+iOS), offline penuh | — |
| **F4 Champion** | rekrutmen, KPI, petty cash, aset, integrasi bank | modul rekrutmen, KPI, aset | live tracking, ID card digital | opsional integrasi bank |

---

## 9. Hal yang perlu diputuskan sebelum `git init`

1. Nama module Go & namespace paket (`github.com/eraya/eraya-hr` vs repo internal).
2. Framework mobile final: lihat `workspace/ADR/0002-pilihan-framework-mobile.md` (rekomendasi Flutter + plugin kamera/wajah native; dapat ditinjau ulang). Dokumen ini mengasumsikan Flutter.
3. Apakah mobile ikut monorepo yang sama atau repo terpisah (disarankan: satu monorepo, folder `source/mobile`, agar rilis sinkron dengan API).
4. Model embedding & anti-spoof yang dipilih (lihat `PERBANDINGAN-OPSI-ABSENSI-WAJAH.md`; lisensi komersial wajib dicek). Untuk pilot gratis, lihat §8 dokumen tersebut.
5. Provider notifikasi push (FCM + APNs langsung, atau layanan lain) dan email (SMTP sendiri seperti IAS).
6. Kebutuhan HTTPS webhook di staging (tunnel atau domain staging).
