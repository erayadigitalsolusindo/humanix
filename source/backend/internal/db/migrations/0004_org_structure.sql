-- +goose Up
-- Struktur organisasi per perusahaan (semua tabel bertenant + RLS).
-- Handler/CRUD menyusul F1; tabel disiapkan sekarang agar RLS bisa diuji.

CREATE TABLE branches (
  id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id        uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  code              text NOT NULL,
  name              text NOT NULL,
  address           text,
  timezone          text NOT NULL DEFAULT 'Asia/Jakarta',
  latitude          double precision,
  longitude         double precision,
  geofence_radius_m integer CHECK (geofence_radius_m IS NULL OR geofence_radius_m > 0),
  is_active         boolean NOT NULL DEFAULT true,
  created_at        timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX branches_company_code_key ON branches (company_id, lower(code));

CREATE TABLE departments (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  parent_id  uuid REFERENCES departments(id) ON DELETE SET NULL,
  code       text NOT NULL,
  name       text NOT NULL,
  is_active  boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now(),
  CHECK (parent_id IS NULL OR parent_id <> id)
);
CREATE UNIQUE INDEX departments_company_code_key ON departments (company_id, lower(code));
CREATE INDEX ON departments (company_id, parent_id);

CREATE TABLE positions (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id    uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  department_id uuid REFERENCES departments(id) ON DELETE SET NULL,
  code          text NOT NULL,
  name          text NOT NULL,
  is_active     boolean NOT NULL DEFAULT true,
  created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX positions_company_code_key ON positions (company_id, lower(code));
CREATE INDEX ON positions (company_id, department_id);

CREATE TABLE shifts (
  id                     uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id             uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  name                   text NOT NULL,
  start_time             time NOT NULL,
  end_time               time NOT NULL,
  break_minutes          integer NOT NULL DEFAULT 0 CHECK (break_minutes >= 0),
  late_tolerance_minutes integer NOT NULL DEFAULT 0 CHECK (late_tolerance_minutes >= 0),
  crosses_midnight       boolean GENERATED ALWAYS AS (end_time <= start_time) STORED,
  is_active              boolean NOT NULL DEFAULT true,
  created_at             timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX shifts_company_name_key ON shifts (company_id, lower(name));

ALTER TABLE branches ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON branches
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE departments ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON departments
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE positions ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON positions
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE shifts ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON shifts
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE shifts, positions, departments, branches;
