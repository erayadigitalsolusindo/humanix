-- +goose Up
-- Cuti & izin: jenis cuti (kuota tahunan) dan pengajuan dengan persetujuan.
CREATE TABLE leave_types (
  id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id          uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  code                text NOT NULL,
  name                text NOT NULL,
  annual_quota_days   numeric(6,2) NOT NULL DEFAULT 0 CHECK (annual_quota_days >= 0),
  requires_attachment boolean NOT NULL DEFAULT false,
  is_active           boolean NOT NULL DEFAULT true,
  created_at          timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX leave_types_company_code_key ON leave_types (company_id, lower(code));

CREATE TABLE leave_requests (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id    uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  employee_id   uuid NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
  leave_type_id uuid NOT NULL REFERENCES leave_types(id) ON DELETE RESTRICT,
  start_date    date NOT NULL,
  end_date      date NOT NULL,
  days          integer NOT NULL CHECK (days > 0),
  reason        text NOT NULL,
  status        text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected','cancelled')),
  requested_by  uuid REFERENCES accounts(id) ON DELETE SET NULL,
  reviewed_by   uuid REFERENCES accounts(id) ON DELETE SET NULL,
  reviewed_at   timestamptz,
  review_note   text,
  created_at    timestamptz NOT NULL DEFAULT now(),
  CHECK (end_date >= start_date)
);
CREATE INDEX ON leave_requests (company_id, status, created_at DESC);
CREATE INDEX ON leave_requests (company_id, employee_id, start_date DESC);

ALTER TABLE leave_types ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON leave_types
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE leave_requests ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON leave_requests
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE leave_requests, leave_types;
