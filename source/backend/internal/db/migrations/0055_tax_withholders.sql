-- +goose Up
-- HR-PR-19: multi NPWP pemotong PPh 21 (mis. per cabang). Karyawan memakai pemotong cabangnya,
-- else pemotong default, else nama/NPWP perusahaan.
CREATE TABLE tax_withholders (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id  uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  name        text NOT NULL,
  npwp        text NOT NULL,
  address     text NOT NULL DEFAULT '',
  signer_name text NOT NULL DEFAULT '',
  signer_npwp text NOT NULL DEFAULT '',
  is_default  boolean NOT NULL DEFAULT false,
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX tax_withholders_company_npwp_key ON tax_withholders (company_id, npwp);
CREATE UNIQUE INDEX tax_withholders_company_default_key ON tax_withholders (company_id) WHERE is_default;

ALTER TABLE tax_withholders ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON tax_withholders
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE branches ADD COLUMN withholder_id uuid REFERENCES tax_withholders(id) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE branches DROP COLUMN withholder_id;
DROP TABLE tax_withholders;
