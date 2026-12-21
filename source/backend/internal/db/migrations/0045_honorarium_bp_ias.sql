-- +goose Up
-- Honorarium bukan pegawai: nomor bukti potong PPh 21 (BP21/<tahun>/<urut> per perusahaan) dan status jurnal IAS.
ALTER TABLE honorarium_payments
  ADD COLUMN bp_no           text,
  ADD COLUMN ias_status      text NOT NULL DEFAULT 'none' CHECK (ias_status IN ('none','draft','posted','reversed','failed')),
  ADD COLUMN ias_ref         text,
  ADD COLUMN ias_journal_id  text,
  ADD COLUMN ias_error       text;
-- Data lama diberi nomor berurutan per tahun pembayaran.
UPDATE honorarium_payments h SET bp_no = n.no FROM (
  SELECT id, 'BP21/' || to_char(payment_date,'YYYY') || '/' ||
    lpad(row_number() OVER (PARTITION BY company_id, to_char(payment_date,'YYYY') ORDER BY created_at, id)::text, 4, '0') AS no
  FROM honorarium_payments) n
WHERE n.id = h.id;
ALTER TABLE honorarium_payments ALTER COLUMN bp_no SET NOT NULL;
CREATE UNIQUE INDEX honorarium_payments_bp_no_key ON honorarium_payments (company_id, bp_no);

-- +goose Down
DROP INDEX honorarium_payments_bp_no_key;
ALTER TABLE honorarium_payments DROP COLUMN bp_no, DROP COLUMN ias_status, DROP COLUMN ias_ref, DROP COLUMN ias_journal_id, DROP COLUMN ias_error;
