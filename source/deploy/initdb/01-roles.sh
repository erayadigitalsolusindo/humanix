#!/bin/sh
# Role runtime non-owner: RLS hanya berlaku untuk role yang bukan pemilik tabel.
set -e
psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" <<SQL
CREATE ROLE eraya_hr_app LOGIN PASSWORD '${ERAYA_HR_APP_PASSWORD}' NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
GRANT CONNECT ON DATABASE ${POSTGRES_DB} TO eraya_hr_app;
SQL
