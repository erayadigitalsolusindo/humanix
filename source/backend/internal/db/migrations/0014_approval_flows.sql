-- +goose Up
-- Approval bertingkat (Elite): alur per jenis pengajuan (opsional per departemen), tahap per pengajuan, dan delegasi.
-- Tanpa alur terkonfigurasi, pengajuan tetap disetujui satu tahap oleh pemegang izin modul:approve (perilaku lama).
CREATE TABLE approval_flow_steps (
  id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id          uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  request_type        text NOT NULL CHECK (request_type IN ('leave','attendance_correction','overtime','reimbursement')),
  department_id       uuid REFERENCES departments(id) ON DELETE CASCADE, -- NULL = berlaku untuk semua departemen
  step_no             integer NOT NULL CHECK (step_no BETWEEN 1 AND 10),
  approver_kind       text NOT NULL CHECK (approver_kind IN ('supervisor','role','account')),
  approver_role       text,
  approver_account_id uuid REFERENCES accounts(id) ON DELETE CASCADE,
  created_at          timestamptz NOT NULL DEFAULT now(),
  CHECK ((approver_kind = 'role') = (approver_role IS NOT NULL)),
  CHECK ((approver_kind = 'account') = (approver_account_id IS NOT NULL))
);
CREATE UNIQUE INDEX approval_flow_steps_key ON approval_flow_steps
  (company_id, request_type, COALESCE(department_id, '00000000-0000-0000-0000-000000000000'::uuid), step_no);

-- Tahap per pengajuan, dibentuk saat pengajuan dibuat. approver_account_id terisi untuk supervisor/account.
CREATE TABLE approval_steps (
  id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id          uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  request_type        text NOT NULL,
  request_id          uuid NOT NULL,
  employee_id         uuid NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
  summary             text NOT NULL DEFAULT '',   -- ringkasan pengajuan untuk kotak masuk penyetuju
  step_no             integer NOT NULL,
  approver_kind       text NOT NULL CHECK (approver_kind IN ('supervisor','role','account')),
  approver_role       text,
  approver_account_id uuid REFERENCES accounts(id) ON DELETE SET NULL,
  status              text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected','cancelled')),
  decided_by          uuid REFERENCES accounts(id) ON DELETE SET NULL,
  decided_at          timestamptz,
  note                text,
  created_at          timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, request_type, request_id, step_no)
);
CREATE INDEX ON approval_steps (company_id, status, created_at);

CREATE TABLE approval_delegations (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id      uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  from_account_id uuid NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
  to_account_id   uuid NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
  start_date      date NOT NULL,
  end_date        date NOT NULL,
  reason          text,
  created_by      uuid REFERENCES accounts(id) ON DELETE SET NULL,
  created_at      timestamptz NOT NULL DEFAULT now(),
  CHECK (end_date >= start_date),
  CHECK (from_account_id <> to_account_id)
);
CREATE INDEX ON approval_delegations (company_id, from_account_id, start_date, end_date);

ALTER TABLE approval_flow_steps ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON approval_flow_steps
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE approval_steps ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON approval_steps
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE approval_delegations ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON approval_delegations
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE approval_delegations, approval_steps, approval_flow_steps;
