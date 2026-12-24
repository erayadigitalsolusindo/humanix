-- +goose Up
-- Inventaris aset lengkap: lokasi, garansi, masa manfaat (penyusutan garis lurus), status, catatan pengembalian, dan riwayat perawatan.
ALTER TABLE assets
  ADD COLUMN location           text,
  ADD COLUMN warranty_until     date,
  ADD COLUMN useful_life_months integer NOT NULL DEFAULT 0 CHECK (useful_life_months BETWEEN 0 AND 600), -- 0 = tidak disusutkan
  ADD COLUMN status             text NOT NULL DEFAULT 'active' CHECK (status IN ('active','repair','lost','disposed'));

ALTER TABLE asset_assignments
  ADD COLUMN return_condition text CHECK (return_condition IN ('good','fair','damaged')),
  ADD COLUMN return_note      text;

CREATE TABLE asset_maintenance (
  id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id        uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  asset_id          uuid NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
  service_date      date NOT NULL,
  description       text NOT NULL,
  vendor            text,
  cost              bigint NOT NULL DEFAULT 0 CHECK (cost >= 0),
  next_service_date date CHECK (next_service_date > service_date),
  created_at        timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON asset_maintenance (company_id, asset_id, service_date DESC);

ALTER TABLE asset_maintenance ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON asset_maintenance
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE asset_maintenance;
ALTER TABLE asset_assignments DROP COLUMN return_condition, DROP COLUMN return_note;
ALTER TABLE assets DROP COLUMN location, DROP COLUMN warranty_until, DROP COLUMN useful_life_months, DROP COLUMN status;
