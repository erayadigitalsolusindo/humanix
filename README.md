# Humanix

Human Management & Intelligence Experience — platform digital untuk mengelola, mengembangkan, dan mengoptimalkan sumber daya manusia dalam organisasi.

Aplikasi HR, absensi, dan penggajian (kode internal: Eraya HR) yang terhubung ke IAS (Intelligent Accounting System).

- Dokumen produk & teknis: `workspace/` (mulai dari `workspace/PRD-ERAYA-HR.md`).
- Rencana repo & fase: `workspace/RENCANA-REPO-ERAYA-HR.md`.
- Aturan kerja untuk kontributor & agen: `AGENTS.md`.
- Cara menjalankan dev: `docs/DEV-ENV.md`.

## Status

F0–F1 selesai, F2 (payroll) MVP berjalan — backend Go (auth lokal + Eraya SSO, direktori, RBAC, organisasi, karyawan + impor CSV, absensi GPS+selfie+geofence, cuti, time tracker, dasbor, payroll: komponen gaji, lembur, kasbon, PPh 21 TER/Pasal 17, THR, slip PDF, jurnal IAS; migrasi 0001–0009), web SvelteKit (`source/web`), mobile Flutter (`source/mobile`).

## Perintah cepat

```bash
cd source/backend
go build ./...
go test ./...

cd ../web
bun run check && bun run build

cd ../mobile
flutter analyze && flutter test
```

Gerbang lengkap: `powershell.exe -NoProfile -ExecutionPolicy Bypass -File scripts/ci.ps1`.
