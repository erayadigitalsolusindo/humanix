-- +goose Up
-- HR-PR-05: honorarium bukan pegawai (narasumber, dokter tamu, konsultan perorangan).
-- PPh 21 = tarif Pasal 17 × DPP; DPP = 50% bruto, kumulatif per penerima (NIK) dalam tahun kalender (PMK 168/2023).
CREATE TABLE honorarium_payments (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id   uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  payee_name   text NOT NULL CHECK (length(payee_name) BETWEEN 1 AND 200),
  payee_nik    text NOT NULL CHECK (payee_nik ~ '^[0-9]{16}$'),
  payee_npwp   text NOT NULL DEFAULT '',
  payment_date date NOT NULL,
  description  text NOT NULL CHECK (length(description) BETWEEN 1 AND 300),
  gross        bigint NOT NULL CHECK (gross > 0),
  dpp          bigint NOT NULL CHECK (dpp >= 0),
  pph21        bigint NOT NULL CHECK (pph21 >= 0),
  net          bigint NOT NULL,
  created_by   uuid REFERENCES accounts(id) ON DELETE SET NULL,
  created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON honorarium_payments (company_id, payment_date DESC);
CREATE INDEX ON honorarium_payments (company_id, payee_nik, payment_date);

ALTER TABLE honorarium_payments ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON honorarium_payments
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE honorarium_payments;
