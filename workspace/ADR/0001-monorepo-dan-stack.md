# ADR 0001 — Monorepo dan stack Eraya HR

- Status: diterima (Des 2026)
- Konteks: `RENCANA-REPO-ERAYA-HR.md`, `PRD-ERAYA-HR.md` §6.1

## Keputusan

1. Satu monorepo `eraya_hr` dengan `source/backend`, `source/web`, `source/mobile`, `source/deploy`, `workspace/`, `docs/`, `scripts/`.
2. Backend Go (chi, pgx/v5, goose, slog, go-redis) dengan module `eraya-hr/backend`.
3. PostgreSQL 16 + RLS per `company_id`; aplikasi konek sebagai role non-owner `eraya_hr_app`.
4. Web SvelteKit + Tailwind v4 + bits-ui + TanStack Query + zod; mobile Flutter.
5. Migrasi goose append-only; kontrak API di `source/backend/api/openapi.yaml`.

## Alasan

- Sama dengan IAS supaya tim yang sama bisa memelihara keduanya.
- Kontrak API, tipe, dan rilis web/mobile berubah bersamaan dalam satu commit.
- RLS terbukti mengisolasi tenant di IAS.

## Konsekuensi

- Struktur folder dan perintah mengikuti IAS; `scripts/ci.ps1` menjadi gerbang tunggal.
- Modul baru dibuat sebagai folder di `internal/<modul>` + migrasi baru, tanpa mengubah `cmd/`.
