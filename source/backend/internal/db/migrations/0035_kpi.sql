-- +goose Up
-- KPI / penilaian kinerja periode (HR-EMP-08): master indikator dan penilaian karyawan.
CREATE TABLE kpi_indicators (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  code       text NOT NULL,
  name       text NOT NULL,
  unit       text,
  weight     integer NOT NULL DEFAULT 1 CHECK (weight BETWEEN 1 AND 100),
  is_active  boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX kpi_indicators_company_code_key ON kpi_indicators (company_id, lower(code));

CREATE TABLE kpi_evaluations (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id  uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  employee_id uuid NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
  period      text NOT NULL,
  total_score numeric(5,2) NOT NULL DEFAULT 0,
  grade       text NOT NULL DEFAULT 'D' CHECK (grade IN ('A','B','C','D')),
  note        text,
  created_by  uuid REFERENCES accounts(id) ON DELETE SET NULL,
  updated_by  uuid REFERENCES accounts(id) ON DELETE SET NULL,
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX kpi_evaluations_company_emp_period_key ON kpi_evaluations (company_id, employee_id, lower(period));
CREATE INDEX ON kpi_evaluations (company_id, period);

CREATE TABLE kpi_evaluation_items (
  id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id     uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  evaluation_id  uuid NOT NULL REFERENCES kpi_evaluations(id) ON DELETE CASCADE,
  indicator_id   uuid REFERENCES kpi_indicators(id) ON DELETE SET NULL,
  indicator_name text NOT NULL,
  weight         integer NOT NULL CHECK (weight BETWEEN 1 AND 100),
  score          integer NOT NULL CHECK (score BETWEEN 0 AND 100),
  note           text,
  created_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON kpi_evaluation_items (company_id, evaluation_id);
CREATE INDEX ON kpi_evaluation_items (company_id, indicator_id);

ALTER TABLE kpi_indicators ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON kpi_indicators
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE kpi_evaluations ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON kpi_evaluations
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE kpi_evaluation_items ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON kpi_evaluation_items
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE kpi_evaluation_items, kpi_evaluations, kpi_indicators;
