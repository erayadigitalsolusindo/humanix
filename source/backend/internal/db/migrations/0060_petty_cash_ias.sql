-- +goose Up
-- Jurnal kas kecil ke IAS (draf): status per mutasi, diperbarui webhook IAS lewat ias_ref.
ALTER TABLE petty_cash_transactions
  ADD COLUMN ias_status     text NOT NULL DEFAULT 'none' CHECK (ias_status IN ('none','draft','posted','reversed','failed')),
  ADD COLUMN ias_ref        text,
  ADD COLUMN ias_journal_id text,
  ADD COLUMN ias_error      text;

-- +goose Down
ALTER TABLE petty_cash_transactions DROP COLUMN ias_status, DROP COLUMN ias_ref, DROP COLUMN ias_journal_id, DROP COLUMN ias_error;
