-- +goose Up
-- Tahap bawaan 'permission' (pemegang izin modul:approve) untuk pengajuan tanpa alur, agar muncul di
-- kotak persetujuan (web & mobile). Nota reimbursement (banyak foto) dan foto profil karyawan.

ALTER TABLE approval_steps DROP CONSTRAINT approval_steps_approver_kind_check;
ALTER TABLE approval_steps ADD CONSTRAINT approval_steps_approver_kind_check
  CHECK (approver_kind IN ('supervisor','role','account','permission'));

-- Pengajuan pending lama yang belum punya tahap.
INSERT INTO approval_steps (company_id, request_type, request_id, employee_id, summary, step_no, approver_kind)
SELECT r.company_id, 'leave', r.id, r.employee_id, 'Cuti ' || to_char(r.start_date,'YYYY-MM-DD') || ' s/d ' || to_char(r.end_date,'YYYY-MM-DD'), 1, 'permission'
FROM leave_requests r WHERE r.status='pending'
  AND NOT EXISTS (SELECT 1 FROM approval_steps s WHERE s.request_type='leave' AND s.request_id=r.id);
INSERT INTO approval_steps (company_id, request_type, request_id, employee_id, summary, step_no, approver_kind)
SELECT r.company_id, 'attendance_correction', r.id, r.employee_id, 'Koreksi presensi ' || to_char(r.date,'YYYY-MM-DD'), 1, 'permission'
FROM attendance_corrections r WHERE r.status='pending'
  AND NOT EXISTS (SELECT 1 FROM approval_steps s WHERE s.request_type='attendance_correction' AND s.request_id=r.id);
INSERT INTO approval_steps (company_id, request_type, request_id, employee_id, summary, step_no, approver_kind)
SELECT r.company_id, 'overtime', r.id, r.employee_id, 'Lembur ' || r.hours || ' jam (' || to_char(r.date,'YYYY-MM-DD') || ')', 1, 'permission'
FROM overtime_requests r WHERE r.status='pending'
  AND NOT EXISTS (SELECT 1 FROM approval_steps s WHERE s.request_type='overtime' AND s.request_id=r.id);
INSERT INTO approval_steps (company_id, request_type, request_id, employee_id, summary, step_no, approver_kind)
SELECT r.company_id, 'reimbursement', r.id, r.employee_id, 'Reimbursement ' || r.category || ' (' || to_char(r.expense_date,'YYYY-MM-DD') || ')', 1, 'permission'
FROM reimbursements r WHERE r.status='pending'
  AND NOT EXISTS (SELECT 1 FROM approval_steps s WHERE s.request_type='reimbursement' AND s.request_id=r.id);

-- Foto nota: data URL gambar, maks 5 per pengajuan.
ALTER TABLE reimbursements ADD COLUMN attachments text[] NOT NULL DEFAULT '{}';
-- Foto profil karyawan (data URL, dipotong persegi di aplikasi).
ALTER TABLE employees ADD COLUMN photo text;

-- +goose Down
ALTER TABLE employees DROP COLUMN photo;
ALTER TABLE reimbursements DROP COLUMN attachments;
DELETE FROM approval_steps WHERE approver_kind='permission';
ALTER TABLE approval_steps DROP CONSTRAINT approval_steps_approver_kind_check;
ALTER TABLE approval_steps ADD CONSTRAINT approval_steps_approver_kind_check
  CHECK (approver_kind IN ('supervisor','role','account'));
