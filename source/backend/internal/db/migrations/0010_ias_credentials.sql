-- +goose Up
-- Kredensial IAS per perusahaan (diisi lewat UI). Secret dienkripsi AES-256-GCM dengan SECRET_KEY server.
CREATE TABLE ias_credentials (
  company_id  uuid PRIMARY KEY REFERENCES companies(id) ON DELETE CASCADE,
  base_url    text NOT NULL,
  key_id      text NOT NULL,
  secret_enc  bytea NOT NULL,
  updated_by  uuid REFERENCES accounts(id) ON DELETE SET NULL,
  updated_at  timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE ias_credentials ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON ias_credentials
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE ias_credentials;
