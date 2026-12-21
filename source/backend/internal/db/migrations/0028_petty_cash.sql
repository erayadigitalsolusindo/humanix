-- +goose Up
-- Kas kecil (petty cash): beberapa dompet kas kecil per perusahaan + mutasi top up / pengeluaran.
CREATE TABLE petty_cash_accounts (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id      uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  name            text NOT NULL,
  custodian       text,
  opening_balance bigint NOT NULL DEFAULT 0 CHECK (opening_balance >= 0),
  is_active       boolean NOT NULL DEFAULT true,
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_at      timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX petty_cash_accounts_company_name_key ON petty_cash_accounts (company_id, lower(name));

CREATE TABLE petty_cash_transactions (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id  uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  account_id  uuid NOT NULL REFERENCES petty_cash_accounts(id) ON DELETE CASCADE,
  type        text NOT NULL CHECK (type IN ('topup','expense')),
  txn_date    date NOT NULL DEFAULT CURRENT_DATE,
  category    text NOT NULL DEFAULT '',
  description text NOT NULL,
  amount      bigint NOT NULL CHECK (amount > 0),
  created_by  uuid REFERENCES accounts(id) ON DELETE SET NULL,
  created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON petty_cash_transactions (company_id, account_id, txn_date DESC, created_at DESC);

ALTER TABLE petty_cash_accounts ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON petty_cash_accounts
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE petty_cash_transactions ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON petty_cash_transactions
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE petty_cash_transactions, petty_cash_accounts;
