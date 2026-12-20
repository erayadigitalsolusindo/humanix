-- +goose Up
-- Master karyawan + kontrak (tabel bertenant + RLS).
CREATE TABLE employees (
  id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id          uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  account_id          uuid REFERENCES accounts(id) ON DELETE SET NULL, -- tautan akun ESS (opsional)
  employee_no         text NOT NULL,
  nik                 text,
  name                text NOT NULL,
  email               text,
  phone               text,
  address             text,
  birth_place         text,
  birth_date          date,
  gender              text CHECK (gender IN ('male','female')),
  marital_status      text CHECK (marital_status IN ('single','married','divorced','widowed')),
  ptkp_status         text,
  npwp                text,
  bpjs_kesehatan      text,
  bpjs_ketenagakerjaan text,
  branch_id           uuid REFERENCES branches(id) ON DELETE SET NULL,
  department_id       uuid REFERENCES departments(id) ON DELETE SET NULL,
  position_id         uuid REFERENCES positions(id) ON DELETE SET NULL,
  shift_id            uuid REFERENCES shifts(id) ON DELETE SET NULL,
  supervisor_id       uuid REFERENCES employees(id) ON DELETE SET NULL,
  employment_status   text NOT NULL DEFAULT 'permanent'
                      CHECK (employment_status IN ('permanent','contract','intern','daily')),
  join_date           date NOT NULL DEFAULT CURRENT_DATE,
  end_date            date,
  status              text NOT NULL DEFAULT 'active' CHECK (status IN ('active','inactive')),
  created_at          timestamptz NOT NULL DEFAULT now(),
  updated_at          timestamptz NOT NULL DEFAULT now(),
  CHECK (supervisor_id IS NULL OR supervisor_id <> id),
  CHECK (end_date IS NULL OR end_date >= join_date)
);
CREATE UNIQUE INDEX employees_company_no_key ON employees (company_id, lower(employee_no));
CREATE UNIQUE INDEX employees_company_nik_key ON employees (company_id, lower(nik)) WHERE nik IS NOT NULL;
CREATE INDEX ON employees (company_id, status);
CREATE INDEX ON employees (company_id, department_id);
CREATE INDEX ON employees (company_id, email);

CREATE TABLE employee_contracts (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id    uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  employee_id   uuid NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
  contract_no   text NOT NULL,
  contract_type text NOT NULL DEFAULT 'pkwt' CHECK (contract_type IN ('pkwtt','pkwt','internship','other')),
  start_date    date NOT NULL,
  end_date      date,
  notes         text,
  created_at    timestamptz NOT NULL DEFAULT now(),
  CHECK (end_date IS NULL OR end_date >= start_date)
);
CREATE INDEX ON employee_contracts (company_id, employee_id);
CREATE UNIQUE INDEX employee_contracts_company_no_key ON employee_contracts (company_id, lower(contract_no));

ALTER TABLE employees ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON employees
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE employee_contracts ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON employee_contracts
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE employee_contracts, employees;
