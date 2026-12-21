-- +goose Up
-- HR-PR-04: pembatalan payroll final (reversal) + run koreksi pada periode yang sama, dengan jurnal balik ke IAS.
ALTER TABLE payroll_runs DROP CONSTRAINT payroll_runs_status_check;
ALTER TABLE payroll_runs ADD CONSTRAINT payroll_runs_status_check CHECK (status IN ('draft','finalized','cancelled'));
-- Run yang dibatalkan tidak menghalangi run koreksi untuk periode & jenis yang sama.
ALTER TABLE payroll_runs DROP CONSTRAINT payroll_runs_company_id_period_run_type_key;
CREATE UNIQUE INDEX payroll_runs_active_period_key ON payroll_runs (company_id, period, run_type) WHERE status <> 'cancelled';
ALTER TABLE payroll_runs
  ADD COLUMN cancelled_at            timestamptz,
  ADD COLUMN cancelled_by            uuid REFERENCES accounts(id) ON DELETE SET NULL,
  ADD COLUMN cancel_reason           text,
  ADD COLUMN corrects_run_id         uuid REFERENCES payroll_runs(id) ON DELETE SET NULL,
  ADD COLUMN reversal_ias_status     text NOT NULL DEFAULT 'none' CHECK (reversal_ias_status IN ('none','draft','posted','reversed','failed')),
  ADD COLUMN reversal_ias_ref        text,
  ADD COLUMN reversal_ias_journal_id text,
  ADD COLUMN reversal_ias_error      text;

-- +goose Down
ALTER TABLE payroll_runs DROP COLUMN cancelled_at, DROP COLUMN cancelled_by, DROP COLUMN cancel_reason, DROP COLUMN corrects_run_id,
  DROP COLUMN reversal_ias_status, DROP COLUMN reversal_ias_ref, DROP COLUMN reversal_ias_journal_id, DROP COLUMN reversal_ias_error;
DROP INDEX payroll_runs_active_period_key;
DELETE FROM payroll_runs WHERE status = 'cancelled';
ALTER TABLE payroll_runs ADD CONSTRAINT payroll_runs_company_id_period_run_type_key UNIQUE (company_id, period, run_type);
ALTER TABLE payroll_runs DROP CONSTRAINT payroll_runs_status_check;
ALTER TABLE payroll_runs ADD CONSTRAINT payroll_runs_status_check CHECK (status IN ('draft','finalized'));
