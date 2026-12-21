-- +goose Up
-- HR-PR-08: tata letak slip gaji PDF per perusahaan (logo, teks kop/kaki, penanda tangan + gambar tanda tangan).
CREATE TABLE payslip_settings (
  company_id   uuid PRIMARY KEY REFERENCES companies(id) ON DELETE CASCADE,
  logo         text CHECK (logo IS NULL OR length(logo) <= 400000),
  header_text  text NOT NULL DEFAULT '' CHECK (length(header_text) <= 300),
  footer_text  text NOT NULL DEFAULT '' CHECK (length(footer_text) <= 500),
  signer_name  text NOT NULL DEFAULT '' CHECK (length(signer_name) <= 100),
  signer_title text NOT NULL DEFAULT '' CHECK (length(signer_title) <= 100),
  signature    text CHECK (signature IS NULL OR length(signature) <= 400000),
  updated_at   timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE payslip_settings ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON payslip_settings
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE payslip_settings;
