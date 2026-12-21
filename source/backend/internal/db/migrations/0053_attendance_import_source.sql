-- +goose Up
-- HR-ATT-19 / HR-ATT-12: sumber presensi 'import' (berkas CSV/Excel) dan 'device' (log mesin fingerprint).
-- Daftar nilai lama dibaca dari constraint yang ada supaya nilai dari migrasi lain tidak hilang.
-- +goose StatementBegin
DO $$
DECLARE vals text[];
BEGIN
  SELECT array_agg(m[1]) INTO vals
    FROM pg_constraint c, regexp_matches(pg_get_constraintdef(c.oid), '''([a-z_]+)''', 'g') m
   WHERE c.conname = 'attendance_records_source_check' AND c.conrelid = 'attendance_records'::regclass;
  vals := ARRAY(SELECT DISTINCT v FROM unnest(COALESCE(vals, '{}') || ARRAY['mobile','mobile_offline','correction','import','device']) v ORDER BY v);
  ALTER TABLE attendance_records DROP CONSTRAINT IF EXISTS attendance_records_source_check;
  -- IN (...) dinormalisasi PG menjadi ARRAY['..'::text, ...] sehingga regex di atas tetap bisa membacanya.
  EXECUTE format('ALTER TABLE attendance_records ADD CONSTRAINT attendance_records_source_check CHECK (source IN (%s))',
    (SELECT string_agg(quote_literal(v), ',') FROM unnest(vals) v));
END $$;
-- +goose StatementEnd

-- +goose Down
UPDATE attendance_records SET source = 'correction' WHERE source IN ('import','device');
-- +goose StatementBegin
DO $$
DECLARE vals text[];
BEGIN
  SELECT array_agg(m[1]) INTO vals
    FROM pg_constraint c, regexp_matches(pg_get_constraintdef(c.oid), '''([a-z_]+)''', 'g') m
   WHERE c.conname = 'attendance_records_source_check' AND c.conrelid = 'attendance_records'::regclass;
  vals := ARRAY(SELECT v FROM unnest(vals) v WHERE v NOT IN ('import','device'));
  ALTER TABLE attendance_records DROP CONSTRAINT attendance_records_source_check;
  -- IN (...) dinormalisasi PG menjadi ARRAY['..'::text, ...] sehingga regex di atas tetap bisa membacanya.
  EXECUTE format('ALTER TABLE attendance_records ADD CONSTRAINT attendance_records_source_check CHECK (source IN (%s))',
    (SELECT string_agg(quote_literal(v), ',') FROM unnest(vals) v));
END $$;
-- +goose StatementEnd
