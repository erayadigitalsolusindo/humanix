-- +goose Up
-- Payroll F2: komponen gaji, gaji karyawan, periode gajian, item/slip, lembur, kasbon, mapping akun IAS.

CREATE TABLE payroll_components (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id  uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  code        text NOT NULL,
  name        text NOT NULL,
  type        text NOT NULL CHECK (type IN ('earning','deduction')),
  is_fixed    boolean NOT NULL DEFAULT true,
  is_taxable  boolean NOT NULL DEFAULT true,
  sort_order  integer NOT NULL DEFAULT 0,
  is_active   boolean NOT NULL DEFAULT true,
  created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX payroll_components_company_code_key ON payroll_components (company_id, lower(code));

CREATE TABLE employee_salary_components (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id   uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  employee_id  uuid NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
  component_id uuid NOT NULL REFERENCES payroll_components(id) ON DELETE CASCADE,
  amount       bigint NOT NULL CHECK (amount >= 0),
  created_at   timestamptz NOT NULL DEFAULT now(),
  updated_at   timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, employee_id, component_id)
);
CREATE INDEX ON employee_salary_components (company_id, employee_id);

CREATE TABLE payroll_runs (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id      uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  period          text NOT NULL CHECK (period ~ '^[0-9]{4}-(0[1-9]|1[0-2])$'),
  run_type        text NOT NULL DEFAULT 'monthly' CHECK (run_type IN ('monthly','thr')),
  run_no          text NOT NULL,
  status          text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','finalized')),
  gross_total     bigint NOT NULL DEFAULT 0,
  deduction_total bigint NOT NULL DEFAULT 0,
  pph_total       bigint NOT NULL DEFAULT 0,
  net_total       bigint NOT NULL DEFAULT 0,
  ias_status      text NOT NULL DEFAULT 'none' CHECK (ias_status IN ('none','draft','posted','reversed','failed')),
  ias_ref         text,
  ias_journal_id  text,
  ias_number      text,
  ias_error       text,
  ias_posted_at   timestamptz,
  calculated_at   timestamptz,
  finalized_at    timestamptz,
  finalized_by    uuid REFERENCES accounts(id) ON DELETE SET NULL,
  created_by      uuid REFERENCES accounts(id) ON DELETE SET NULL,
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_at      timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, period, run_type)
);
CREATE INDEX ON payroll_runs (company_id, period DESC);

CREATE TABLE payroll_items (
  id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id       uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  run_id           uuid NOT NULL REFERENCES payroll_runs(id) ON DELETE CASCADE,
  employee_id      uuid NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
  employee_name    text NOT NULL,
  position_name    text NOT NULL DEFAULT '',
  department_name  text NOT NULL DEFAULT '',
  base_salary      bigint NOT NULL DEFAULT 0,
  earnings_total   bigint NOT NULL DEFAULT 0,
  deductions_total bigint NOT NULL DEFAULT 0,
  pph21            bigint NOT NULL DEFAULT 0,
  net_pay          bigint NOT NULL DEFAULT 0,
  ptkp_status      text,
  ter_category     text,
  ter_rate         numeric(6,3) NOT NULL DEFAULT 0,
  breakdown        jsonb NOT NULL DEFAULT '[]',
  slip_no          text,
  created_at       timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, run_id, employee_id)
);
CREATE INDEX ON payroll_items (company_id, employee_id);
CREATE UNIQUE INDEX payroll_items_slip_no_key ON payroll_items (company_id, slip_no) WHERE slip_no IS NOT NULL;

CREATE TABLE overtime_requests (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id   uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  employee_id  uuid NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
  date         date NOT NULL,
  hours        numeric(5,2) NOT NULL CHECK (hours > 0 AND hours <= 24),
  reason       text NOT NULL,
  status       text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected')),
  amount       bigint NOT NULL DEFAULT 0,
  requested_by uuid REFERENCES accounts(id) ON DELETE SET NULL,
  reviewed_by  uuid REFERENCES accounts(id) ON DELETE SET NULL,
  reviewed_at  timestamptz,
  created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON overtime_requests (company_id, status, date DESC);
CREATE INDEX ON overtime_requests (company_id, employee_id, date);

CREATE TABLE cash_advances (
  id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id        uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  employee_id       uuid NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
  amount            bigint NOT NULL CHECK (amount > 0),
  monthly_deduction bigint NOT NULL CHECK (monthly_deduction > 0),
  remaining         bigint NOT NULL CHECK (remaining >= 0),
  note              text,
  status            text NOT NULL DEFAULT 'active' CHECK (status IN ('active','paid','cancelled')),
  created_by        uuid REFERENCES accounts(id) ON DELETE SET NULL,
  created_at        timestamptz NOT NULL DEFAULT now(),
  updated_at        timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON cash_advances (company_id, employee_id, status);

CREATE TABLE ias_account_mappings (
  company_id   uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  key          text NOT NULL,
  account_code text NOT NULL,
  updated_at   timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (company_id, key)
);

ALTER TABLE payroll_components ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON payroll_components
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE employee_salary_components ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON employee_salary_components
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE payroll_runs ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON payroll_runs
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE payroll_items ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON payroll_items
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE overtime_requests ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON overtime_requests
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE cash_advances ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON cash_advances
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE ias_account_mappings ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON ias_account_mappings
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE ias_account_mappings, cash_advances, overtime_requests, payroll_items, payroll_runs, employee_salary_components, payroll_components;
