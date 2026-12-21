-- +goose Up
-- Kredensial REST API eksternal (HMAC-SHA256) per perusahaan, mis. SIMRS Khanza.
-- Tabel direktori: dicari lewat key_id sebelum perusahaan diketahui, jadi tanpa RLS
-- dan wajib difilter company_id di service (internal/extapi).
CREATE TABLE api_clients (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id   uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  name         text NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
  key_id       text NOT NULL UNIQUE,
  secret_enc   bytea NOT NULL,
  scopes       text[] NOT NULL DEFAULT '{}',
  allowed_ips  text[] NOT NULL DEFAULT '{}',
  rate_limit   int NOT NULL DEFAULT 120 CHECK (rate_limit BETWEEN 1 AND 10000),
  created_by   uuid REFERENCES accounts(id) ON DELETE SET NULL,
  created_at   timestamptz NOT NULL DEFAULT now(),
  last_used_at timestamptz,
  revoked_at   timestamptz
);
CREATE INDEX ON api_clients (company_id, created_at DESC);

-- +goose Down
DROP TABLE api_clients;
