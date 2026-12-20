-- +goose Up
-- Penyelesaian F2: reimbursement, klien & tugas (time tracker), nomor bukti potong 1721-A1.

CREATE TABLE reimbursements (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id    uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  employee_id   uuid NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
  category      text NOT NULL,
  expense_date  date NOT NULL,
  amount        bigint NOT NULL CHECK (amount > 0),
  note          text,
  receipt_url   text,
  status        text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected')),
  review_note   text,
  reviewed_by   uuid REFERENCES accounts(id) ON DELETE SET NULL,
  reviewed_at   timestamptz,
  paid_run_id   uuid REFERENCES payroll_runs(id) ON DELETE SET NULL,
  requested_by  uuid REFERENCES accounts(id) ON DELETE SET NULL,
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON reimbursements (company_id, status, expense_date DESC);
CREATE INDEX ON reimbursements (company_id, employee_id);

CREATE TABLE clients (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id    uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  name          text NOT NULL,
  contact_name  text,
  contact_email text,
  phone         text,
  note          text,
  is_active     boolean NOT NULL DEFAULT true,
  created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX clients_company_name_key ON clients (company_id, lower(name));

CREATE TABLE tasks (
  id                   uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id           uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  client_id            uuid REFERENCES clients(id) ON DELETE SET NULL,
  title                text NOT NULL,
  description          text,
  status               text NOT NULL DEFAULT 'todo' CHECK (status IN ('todo','in_progress','done')),
  due_date             date,
  assigned_employee_id uuid REFERENCES employees(id) ON DELETE SET NULL,
  created_by           uuid REFERENCES accounts(id) ON DELETE SET NULL,
  created_at           timestamptz NOT NULL DEFAULT now(),
  updated_at           timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON tasks (company_id, status, due_date);

ALTER TABLE time_entries ADD COLUMN task_id uuid REFERENCES tasks(id) ON DELETE SET NULL;
ALTER TABLE time_entries ADD COLUMN client_id uuid REFERENCES clients(id) ON DELETE SET NULL;
CREATE INDEX ON time_entries (company_id, task_id);

-- Nomor bukti potong tahunan 1721-A1 per karyawan per tahun pajak.
CREATE TABLE payroll_a1_slips (
  company_id   uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  tax_year     integer NOT NULL CHECK (tax_year >= 2000),
  employee_id  uuid NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
  number       text NOT NULL,
  issued_by    uuid REFERENCES accounts(id) ON DELETE SET NULL,
  issued_at    timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (company_id, tax_year, employee_id),
  UNIQUE (company_id, number)
);

ALTER TABLE reimbursements ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON reimbursements
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE clients ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON clients
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE tasks ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON tasks
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE payroll_a1_slips ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON payroll_a1_slips
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
ALTER TABLE time_entries DROP COLUMN client_id, DROP COLUMN task_id;
DROP TABLE payroll_a1_slips, tasks, clients, reimbursements;
