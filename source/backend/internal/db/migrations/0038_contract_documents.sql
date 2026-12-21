-- +goose Up
-- HR-EMP-03: lampiran PDF kontrak (data URL, maks ±2 MB) dan penanda pengingat kontrak berakhir sudah dikirim.
ALTER TABLE employee_contracts
  ADD COLUMN attachment       text CHECK (attachment IS NULL OR length(attachment) <= 2800000),
  ADD COLUMN reminder_sent_at timestamptz;
CREATE INDEX ON employee_contracts (company_id, end_date) WHERE end_date IS NOT NULL;

-- +goose Down
ALTER TABLE employee_contracts DROP COLUMN attachment, DROP COLUMN reminder_sent_at;
