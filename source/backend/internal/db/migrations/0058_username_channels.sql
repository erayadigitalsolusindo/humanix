-- +goose Up
-- Login karyawan tanpa email: username unik (huruf kecil) di akun.
ALTER TABLE accounts ADD COLUMN username text CHECK (username ~ '^[a-z0-9._-]{3,50}$');
CREATE UNIQUE INDEX accounts_username_key ON accounts (username) WHERE username IS NOT NULL;

-- Izin kanal web:view & mobile:view. Peran yang sudah ada tetap boleh memakai keduanya.
INSERT INTO role_permissions (role_id, company_id, module, action)
SELECT r.id, r.company_id, c.m, 'view' FROM roles r CROSS JOIN (VALUES ('web'), ('mobile')) AS c(m)
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM role_permissions WHERE module IN ('web', 'mobile');
DROP INDEX accounts_username_key;
ALTER TABLE accounts DROP COLUMN username;
