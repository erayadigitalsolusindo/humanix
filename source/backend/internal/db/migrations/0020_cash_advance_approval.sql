-- +goose Up
-- Kasbon yang diajukan karyawan (ESS) menunggu persetujuan dulu; kasbon yang dicatat HR tetap langsung aktif.
ALTER TABLE cash_advances DROP CONSTRAINT cash_advances_status_check;
ALTER TABLE cash_advances ADD CONSTRAINT cash_advances_status_check
  CHECK (status IN ('pending','active','paid','rejected','cancelled'));
ALTER TABLE cash_advances
  ADD COLUMN reviewed_by uuid REFERENCES accounts(id) ON DELETE SET NULL,
  ADD COLUMN reviewed_at timestamptz,
  ADD COLUMN review_note text;

ALTER TABLE approval_flow_steps DROP CONSTRAINT approval_flow_steps_request_type_check;
ALTER TABLE approval_flow_steps ADD CONSTRAINT approval_flow_steps_request_type_check
  CHECK (request_type IN ('leave','attendance_correction','overtime','reimbursement','cash_advance'));

-- +goose Down
DELETE FROM approval_flow_steps WHERE request_type='cash_advance';
DELETE FROM approval_steps WHERE request_type='cash_advance';
ALTER TABLE approval_flow_steps DROP CONSTRAINT approval_flow_steps_request_type_check;
ALTER TABLE approval_flow_steps ADD CONSTRAINT approval_flow_steps_request_type_check
  CHECK (request_type IN ('leave','attendance_correction','overtime','reimbursement'));
UPDATE cash_advances SET status='cancelled' WHERE status IN ('pending','rejected');
ALTER TABLE cash_advances DROP COLUMN review_note, DROP COLUMN reviewed_at, DROP COLUMN reviewed_by;
ALTER TABLE cash_advances DROP CONSTRAINT cash_advances_status_check;
ALTER TABLE cash_advances ADD CONSTRAINT cash_advances_status_check CHECK (status IN ('active','paid','cancelled'));
