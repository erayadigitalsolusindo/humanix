-- +goose Up
-- Nama tampilan (alias) peran. roles.name tetap menjadi kunci yang dirujuk alur persetujuan dan kode; NULL = pakai name.
ALTER TABLE roles ADD COLUMN label text;
UPDATE roles SET label = CASE name
    WHEN 'owner' THEN 'Pemilik'
    WHEN 'admin_hr' THEN 'Admin Human Resource'
    WHEN 'payroll_staff' THEN 'Staf Payroll'
    WHEN 'manager' THEN 'Manajer'
    WHEN 'employee' THEN 'Karyawan'
    WHEN 'auditor' THEN 'Auditor'
  END
WHERE is_system;

-- +goose Down
ALTER TABLE roles DROP COLUMN label;
