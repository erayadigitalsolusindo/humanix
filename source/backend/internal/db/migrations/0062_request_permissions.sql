-- +goose Up
-- Lembur, kasbon, reimbursement punya baris izin sendiri (sebelumnya ikut payroll).
-- Peran lama mendapat aksi yang sama dari payroll, jadi tidak ada yang kehilangan akses.
INSERT INTO role_permissions (role_id, company_id, module, action)
SELECT rp.role_id, rp.company_id, m.target, rp.action
FROM role_permissions rp
CROSS JOIN (VALUES ('overtime'), ('cash_advances'), ('reimbursements')) AS m(target)
WHERE rp.module = 'payroll' AND rp.action IN ('view', 'create', 'approve')
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM role_permissions WHERE module IN ('overtime', 'cash_advances', 'reimbursements');
