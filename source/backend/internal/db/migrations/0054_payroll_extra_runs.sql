-- +goose Up
-- HR-PR-17 slip gaji tambahan di luar periode (run_type 'extra', boleh lebih dari satu per bulan)
-- dan HR-PR-21 tunjangan sisa cuti (baris CUTI di run extra). Nilai run_type lama dibaca dari constraint.
-- +goose StatementBegin
DO $$
DECLARE vals text[];
BEGIN
  SELECT array_agg(m[1]) INTO vals
    FROM pg_constraint c, regexp_matches(pg_get_constraintdef(c.oid), '''([a-z_]+)''', 'g') m
   WHERE c.conname = 'payroll_runs_run_type_check' AND c.conrelid = 'payroll_runs'::regclass;
  vals := ARRAY(SELECT DISTINCT v FROM unnest(COALESCE(vals, '{}') || ARRAY['monthly','thr','extra']) v ORDER BY v);
  ALTER TABLE payroll_runs DROP CONSTRAINT IF EXISTS payroll_runs_run_type_check;
  EXECUTE format('ALTER TABLE payroll_runs ADD CONSTRAINT payroll_runs_run_type_check CHECK (run_type IN (%s))',
    (SELECT string_agg(quote_literal(v), ',') FROM unnest(vals) v));
END $$;
-- +goose StatementEnd
-- 0040 (batal payroll) sudah mengganti constraint unik dengan indeks parsial payroll_runs_active_period_key
-- yang mengecualikan run batal; gabungkan kedua syarat dalam satu indeks.
DROP INDEX IF EXISTS payroll_runs_active_period_key;
ALTER TABLE payroll_runs DROP CONSTRAINT IF EXISTS payroll_runs_company_id_period_run_type_key;
CREATE UNIQUE INDEX payroll_runs_company_id_period_run_type_key ON payroll_runs (company_id, period, run_type) WHERE run_type <> 'extra' AND status <> 'cancelled';

CREATE TABLE payroll_extra_lines (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id  uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  run_id      uuid NOT NULL REFERENCES payroll_runs(id) ON DELETE CASCADE,
  employee_id uuid NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
  code        text NOT NULL,
  name        text NOT NULL,
  amount      bigint NOT NULL CHECK (amount > 0),
  note        text NOT NULL DEFAULT '',
  created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON payroll_extra_lines (company_id, run_id, employee_id);

ALTER TABLE payroll_extra_lines ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON payroll_extra_lines
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE payroll_extra_lines;
DELETE FROM payroll_runs WHERE run_type = 'extra';
DROP INDEX payroll_runs_company_id_period_run_type_key;
CREATE UNIQUE INDEX payroll_runs_active_period_key ON payroll_runs (company_id, period, run_type) WHERE status <> 'cancelled';
-- +goose StatementBegin
DO $$
DECLARE vals text[];
BEGIN
  SELECT array_agg(m[1]) INTO vals
    FROM pg_constraint c, regexp_matches(pg_get_constraintdef(c.oid), '''([a-z_]+)''', 'g') m
   WHERE c.conname = 'payroll_runs_run_type_check' AND c.conrelid = 'payroll_runs'::regclass;
  vals := ARRAY(SELECT v FROM unnest(vals) v WHERE v <> 'extra');
  ALTER TABLE payroll_runs DROP CONSTRAINT payroll_runs_run_type_check;
  EXECUTE format('ALTER TABLE payroll_runs ADD CONSTRAINT payroll_runs_run_type_check CHECK (run_type IN (%s))',
    (SELECT string_agg(quote_literal(v), ',') FROM unnest(vals) v));
END $$;
-- +goose StatementEnd
