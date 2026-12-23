-- +goose Up
-- Hapus karyawan permanen: rincian payroll final tetap ada tanpa identitas (employee_id NULL), karena total payroll,
-- jurnal IAS, dan jurnal balik dihitung dari rincian ini.
ALTER TABLE payroll_items ALTER COLUMN employee_id DROP NOT NULL;
ALTER TABLE payroll_items DROP CONSTRAINT payroll_items_employee_id_fkey;
ALTER TABLE payroll_items ADD CONSTRAINT payroll_items_employee_id_fkey FOREIGN KEY (employee_id) REFERENCES employees(id) ON DELETE SET NULL;

-- +goose Down
-- Gagal bila sudah ada karyawan yang dihapus: rinciannya tidak bisa ditautkan kembali.
ALTER TABLE payroll_items DROP CONSTRAINT payroll_items_employee_id_fkey;
ALTER TABLE payroll_items ADD CONSTRAINT payroll_items_employee_id_fkey FOREIGN KEY (employee_id) REFERENCES employees(id) ON DELETE CASCADE;
ALTER TABLE payroll_items ALTER COLUMN employee_id SET NOT NULL;
