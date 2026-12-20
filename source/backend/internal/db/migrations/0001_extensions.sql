-- +goose Up
-- Role eraya_hr_app dibuat oleh deploy/initdb (butuh CREATEROLE). Role ini TIDAK boleh
-- memiliki tabel; kalau memiliki, RLS tidak berlaku untuknya.
-- +goose StatementBegin
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'eraya_hr_app') THEN
    RAISE EXCEPTION 'role eraya_hr_app missing: create it first (see source/deploy/initdb)';
  END IF;
END $$;
-- +goose StatementEnd
GRANT USAGE ON SCHEMA public TO eraya_hr_app;
ALTER DEFAULT PRIVILEGES GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO eraya_hr_app;
ALTER DEFAULT PRIVILEGES GRANT USAGE, SELECT ON SEQUENCES TO eraya_hr_app;
-- goose membuat goose_db_version sebelum migrasi pertama; /readyz membacanya sebagai role aplikasi.
GRANT SELECT ON goose_db_version TO eraya_hr_app;
CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- +goose Down
REVOKE SELECT ON goose_db_version FROM eraya_hr_app;
DROP EXTENSION IF EXISTS pgcrypto;
ALTER DEFAULT PRIVILEGES REVOKE USAGE, SELECT ON SEQUENCES FROM eraya_hr_app;
ALTER DEFAULT PRIVILEGES REVOKE SELECT, INSERT, UPDATE, DELETE ON TABLES FROM eraya_hr_app;
REVOKE USAGE ON SCHEMA public FROM eraya_hr_app;
