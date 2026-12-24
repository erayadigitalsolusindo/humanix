-- +goose Up
-- Komponen gaji yang tidak dicentang "Kena pajak" keluar dari bruto PPh. Disimpan per slip supaya masa Desember
-- dan 1721-A1 memakai keadaan saat slip dihitung; slip lama = 0 karena pajaknya memang dihitung atas seluruh pendapatan.
ALTER TABLE payroll_items ADD COLUMN nontaxable_total bigint NOT NULL DEFAULT 0 CHECK (nontaxable_total >= 0);
-- Gaji pokok selalu kena pajak (centangnya sebelumnya bisa dimatikan tanpa akibat).
UPDATE payroll_components SET is_taxable = true WHERE code = 'GP' AND NOT is_taxable;

-- +goose Down
ALTER TABLE payroll_items DROP COLUMN nontaxable_total;
