-- +goose Up
-- Field khusus karyawan per perusahaan (mis. gelar, nomor STR): definisi + nilai per karyawan.
CREATE TABLE employee_field_defs (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  key        text NOT NULL,
  label      text NOT NULL,
  field_type text NOT NULL DEFAULT 'text' CHECK (field_type IN ('text','number','date','select','file')),
  options    text[] NOT NULL DEFAULT '{}',
  required   boolean NOT NULL DEFAULT false,
  sort_order integer NOT NULL DEFAULT 0,
  active     boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX employee_field_defs_company_key ON employee_field_defs (company_id, lower(key));

CREATE TABLE employee_field_values (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id  uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  employee_id uuid NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
  field_id    uuid NOT NULL REFERENCES employee_field_defs(id) ON DELETE CASCADE,
  value       text NOT NULL DEFAULT '',
  updated_at  timestamptz NOT NULL DEFAULT now(),
  UNIQUE (employee_id, field_id)
);
CREATE INDEX ON employee_field_values (company_id, field_id);

ALTER TABLE employee_field_defs ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON employee_field_defs
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE employee_field_values ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON employee_field_values
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE employee_field_values, employee_field_defs;
