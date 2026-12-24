-- +goose Up
-- Perusahaan ditambah sekali di HR, lalu dibuat atau ditautkan di IAS (internal/integration/ias/company.go).
-- ias_id: perusahaan IAS yang tertaut (satu lawan satu); NULL = belum. ias_setup: isian untuk membuatnya.
-- ias_sync_pending / ias_sync_error: sama dengan company_members.
ALTER TABLE companies
  ADD COLUMN code text NOT NULL DEFAULT '',
  ADD COLUMN ias_id uuid UNIQUE,
  ADD COLUMN ias_setup jsonb,
  ADD COLUMN ias_sync_pending boolean NOT NULL DEFAULT false,
  ADD COLUMN ias_sync_error text,
  -- Kredensial IAS dari environment menunjuk satu perusahaan IAS. Hanya perusahaan yang sudah ada yang tetap boleh
  -- memakainya; perusahaan baru tidak, supaya jurnalnya tidak masuk ke buku perusahaan lain.
  ADD COLUMN ias_env boolean NOT NULL DEFAULT false;
UPDATE companies SET ias_env = true;

-- +goose Down
ALTER TABLE companies DROP COLUMN code, DROP COLUMN ias_id, DROP COLUMN ias_setup, DROP COLUMN ias_sync_pending,
  DROP COLUMN ias_sync_error, DROP COLUMN ias_env;
