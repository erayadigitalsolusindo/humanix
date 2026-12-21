-- +goose Up
-- Inventaris aset (HR-EMP-09): aset perusahaan dan riwayat serah terima ke karyawan.
CREATE TABLE assets (
  id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id     uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  code           text NOT NULL,
  name           text NOT NULL,
  category       text NOT NULL DEFAULT 'lainnya' CHECK (category IN ('laptop','kendaraan','elektronik','perlengkapan','lainnya')),
  serial_no      text,
  purchase_date  date,
  purchase_price bigint NOT NULL DEFAULT 0 CHECK (purchase_price >= 0),
  condition      text NOT NULL DEFAULT 'good' CHECK (condition IN ('good','fair','damaged')),
  notes          text,
  employee_id    uuid REFERENCES employees(id) ON DELETE SET NULL,
  assigned_at    timestamptz,
  created_at     timestamptz NOT NULL DEFAULT now(),
  updated_at     timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX assets_company_code_key ON assets (company_id, lower(code));
CREATE INDEX ON assets (company_id, employee_id);
CREATE INDEX ON assets (company_id, category);

CREATE TABLE asset_assignments (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id  uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  asset_id    uuid NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
  employee_id uuid NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
  assigned_at timestamptz NOT NULL DEFAULT now(),
  returned_at timestamptz,
  note        text,
  created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON asset_assignments (company_id, asset_id, assigned_at DESC);
CREATE INDEX ON asset_assignments (company_id, employee_id, assigned_at DESC);

ALTER TABLE assets ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON assets
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE asset_assignments ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON asset_assignments
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE asset_assignments, assets;
