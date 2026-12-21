-- +goose Up
-- Riwayat jabatan, mutasi, dan promosi karyawan (HR-EMP-06).
CREATE TABLE employee_career_history (
  id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id         uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  employee_id        uuid NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
  change_type        text NOT NULL CHECK (change_type IN ('initial','promotion','mutation','demotion','other')),
  effective_date     date NOT NULL,
  from_branch_id     uuid REFERENCES branches(id) ON DELETE SET NULL,
  from_department_id uuid REFERENCES departments(id) ON DELETE SET NULL,
  from_position_id   uuid REFERENCES positions(id) ON DELETE SET NULL,
  from_supervisor_id uuid REFERENCES employees(id) ON DELETE SET NULL,
  to_branch_id       uuid REFERENCES branches(id) ON DELETE SET NULL,
  to_department_id   uuid REFERENCES departments(id) ON DELETE SET NULL,
  to_position_id     uuid REFERENCES positions(id) ON DELETE SET NULL,
  to_supervisor_id   uuid REFERENCES employees(id) ON DELETE SET NULL,
  note               text,
  created_by         uuid REFERENCES accounts(id) ON DELETE SET NULL,
  created_at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON employee_career_history (company_id, employee_id, effective_date DESC, created_at DESC);

ALTER TABLE employee_career_history ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON employee_career_history
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE employee_career_history;
