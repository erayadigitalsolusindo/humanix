-- +goose Up
-- HR-ORG-02/05: verifikasi email akun lokal, MFA TOTP, dan undangan anggota lewat email.
ALTER TABLE accounts
  ADD COLUMN email_verified_at timestamptz,
  ADD COLUMN totp_secret_enc   bytea,            -- AES-256-GCM (SECRET_KEY); ada tetapi totp_enabled_at NULL = penyiapan belum dikonfirmasi
  ADD COLUMN totp_enabled_at   timestamptz,
  ADD COLUMN totp_last_step    bigint NOT NULL DEFAULT 0; -- langkah 30 detik terakhir yang dipakai (tolak kode diputar ulang)
-- Akun yang sudah ada sebelum fitur ini dianggap terverifikasi agar penautan SSO & login tidak terganggu.
UPDATE accounts SET email_verified_at = created_at;

-- Tabel direktori (tanpa RLS): dicari lewat hash token sebelum perusahaan diketahui; wajib difilter company_id di service.
CREATE TABLE member_invitations (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id  uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  email       text NOT NULL,
  role_id     uuid NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
  token_hash  text NOT NULL UNIQUE,
  invited_by  uuid REFERENCES accounts(id) ON DELETE SET NULL,
  expires_at  timestamptz NOT NULL,
  accepted_at timestamptz,
  created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON member_invitations (company_id, created_at DESC);

-- +goose Down
DROP TABLE member_invitations;
ALTER TABLE accounts DROP COLUMN email_verified_at, DROP COLUMN totp_secret_enc, DROP COLUMN totp_enabled_at, DROP COLUMN totp_last_step;
