-- +goose Up
-- HR-PR-05: PPh 26 untuk WNA non-residen (20% bruto, tarif P3B bila ada) dan PPh 21 DTP (ditanggung pemerintah).
ALTER TABLE employees
  ADD COLUMN tax_residency text NOT NULL DEFAULT 'resident' CHECK (tax_residency IN ('resident','non_resident')),
  ADD COLUMN pph26_rate    numeric(5,2) NOT NULL DEFAULT 20 CHECK (pph26_rate BETWEEN 0 AND 20),
  ADD COLUMN pph21_dtp     boolean NOT NULL DEFAULT false;

-- pph21 tetap berisi pajak terutang item (PPh 21 atau PPh 26); pph_dtp = bagian yang ditanggung pemerintah (tidak dipotong).
ALTER TABLE payroll_items
  ADD COLUMN tax_type text   NOT NULL DEFAULT 'pph21' CHECK (tax_type IN ('pph21','pph26')),
  ADD COLUMN pph_dtp  bigint NOT NULL DEFAULT 0 CHECK (pph_dtp >= 0);

-- +goose Down
ALTER TABLE payroll_items DROP COLUMN tax_type, DROP COLUMN pph_dtp;
ALTER TABLE employees DROP COLUMN tax_residency, DROP COLUMN pph26_rate, DROP COLUMN pph21_dtp;
