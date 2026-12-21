-- +goose Up
-- HR-LV-02: aturan carry-over sisa cuti per jenis cuti dan penyesuaian saldo (manual oleh HR / hasil carry-over).
ALTER TABLE leave_types
  ADD COLUMN carry_over_max_days      numeric(6,2) NOT NULL DEFAULT 0 CHECK (carry_over_max_days >= 0),
  ADD COLUMN carry_over_expiry_months integer      NOT NULL DEFAULT 0 CHECK (carry_over_expiry_months BETWEEN 0 AND 12);

CREATE TABLE leave_balance_adjustments (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id    uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  employee_id   uuid NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
  leave_type_id uuid NOT NULL REFERENCES leave_types(id) ON DELETE CASCADE,
  year          integer NOT NULL CHECK (year BETWEEN 2000 AND 2100),
  kind          text NOT NULL CHECK (kind IN ('manual','carry_over')),
  days          numeric(6,2) NOT NULL CHECK (days <> 0 AND days BETWEEN -366 AND 366),
  expires_on    date,                       -- hanya carry_over: sisa bawaan hangus setelah tanggal ini
  note          text,
  created_by    uuid REFERENCES accounts(id) ON DELETE SET NULL,
  created_at    timestamptz NOT NULL DEFAULT now(),
  CHECK (kind = 'manual' OR days > 0)
);
CREATE INDEX ON leave_balance_adjustments (company_id, employee_id, year);
CREATE UNIQUE INDEX leave_balance_adjustments_carry_key ON leave_balance_adjustments (company_id, employee_id, leave_type_id, year) WHERE kind = 'carry_over';

ALTER TABLE leave_balance_adjustments ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON leave_balance_adjustments
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE leave_balance_adjustments;
ALTER TABLE leave_types DROP COLUMN carry_over_max_days, DROP COLUMN carry_over_expiry_months;
