-- +goose Up
-- Pengajuan WFH / WFA berbatas tanggal: setelah disetujui, karyawan boleh presensi di luar radius
-- selama start_date..end_date walau departemennya tidak diberi izin work_anywhere.
CREATE TABLE remote_work_requests (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id   uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  employee_id  uuid NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
  kind         text NOT NULL CHECK (kind IN ('wfh','wfa')),
  start_date   date NOT NULL,
  end_date     date NOT NULL,
  reason       text NOT NULL,
  status       text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected','cancelled')),
  requested_by uuid REFERENCES accounts(id) ON DELETE SET NULL,
  reviewed_by  uuid REFERENCES accounts(id) ON DELETE SET NULL,
  reviewed_at  timestamptz,
  review_note  text,
  created_at   timestamptz NOT NULL DEFAULT now(),
  CHECK (end_date >= start_date)
);
-- Cek izin saat presensi & cek bentrok tanggal; juga daftar milik sendiri.
CREATE INDEX remote_work_requests_employee ON remote_work_requests (company_id, employee_id, end_date);
-- Daftar terbaru dengan paginasi kursor, tanpa dan dengan saringan status.
CREATE INDEX remote_work_requests_recent ON remote_work_requests (company_id, created_at DESC, id DESC);
CREATE INDEX remote_work_requests_status ON remote_work_requests (company_id, status, created_at DESC, id DESC);

ALTER TABLE remote_work_requests ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON remote_work_requests
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE approval_flow_steps DROP CONSTRAINT approval_flow_steps_request_type_check;
ALTER TABLE approval_flow_steps ADD CONSTRAINT approval_flow_steps_request_type_check
  CHECK (request_type IN ('leave','attendance_correction','overtime','reimbursement','cash_advance','remote_work'));

-- +goose Down
DELETE FROM approval_flow_steps WHERE request_type='remote_work';
DELETE FROM approval_steps WHERE request_type='remote_work';
ALTER TABLE approval_flow_steps DROP CONSTRAINT approval_flow_steps_request_type_check;
ALTER TABLE approval_flow_steps ADD CONSTRAINT approval_flow_steps_request_type_check
  CHECK (request_type IN ('leave','attendance_correction','overtime','reimbursement','cash_advance'));
DROP TABLE remote_work_requests;
