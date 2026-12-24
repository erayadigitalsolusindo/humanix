-- +goose Up
-- Kunci layar dan batas tidak aktif web, diatur tiap akun di Profil (sama dengan IAS).
-- pin_hash: PIN 6 digit, hash seperti kata sandi; NULL = belum dibuat.
ALTER TABLE accounts
  ADD COLUMN pin_hash     text,
  ADD COLUMN idle_action  text NOT NULL DEFAULT 'lock' CHECK (idle_action IN ('lock', 'logout')),
  ADD COLUMN idle_minutes int NOT NULL DEFAULT 15 CHECK (idle_minutes BETWEEN 5 AND 480);

-- +goose Down
ALTER TABLE accounts DROP COLUMN pin_hash, DROP COLUMN idle_action, DROP COLUMN idle_minutes;
