-- +goose Up
-- Rekening bank karyawan untuk ekspor transfer gaji (CSV/Excel).
ALTER TABLE employees ADD COLUMN bank_name text;
ALTER TABLE employees ADD COLUMN bank_account_no text;
ALTER TABLE employees ADD COLUMN bank_account_name text;
CREATE INDEX ON employees (company_id, bank_account_no) WHERE bank_account_no IS NOT NULL;

-- +goose Down
ALTER TABLE employees DROP COLUMN bank_account_name, DROP COLUMN bank_account_no, DROP COLUMN bank_name;
