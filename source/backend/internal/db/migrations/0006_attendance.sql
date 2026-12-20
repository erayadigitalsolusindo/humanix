-- +goose Up
-- Absensi: lokasi geofence, hari libur, catatan kehadiran (masuk/pulang), koreksi.
CREATE TABLE attendance_locations (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  branch_id  uuid REFERENCES branches(id) ON DELETE SET NULL,
  name       text NOT NULL,
  latitude   double precision NOT NULL,
  longitude  double precision NOT NULL,
  radius_m   integer NOT NULL DEFAULT 100 CHECK (radius_m > 0),
  is_active  boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON attendance_locations (company_id, is_active);

CREATE TABLE holidays (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  date       date NOT NULL,
  name       text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, date)
);

CREATE TABLE attendance_records (
  id                     uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id             uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  employee_id            uuid NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
  date                   date NOT NULL,
  shift_id               uuid REFERENCES shifts(id) ON DELETE SET NULL,
  check_in_at            timestamptz,
  check_in_lat           double precision,
  check_in_lng           double precision,
  check_in_accuracy_m    double precision,
  check_in_selfie        text,                    -- data URL selfie (bukti presensi)
  check_in_location_id   uuid REFERENCES attendance_locations(id) ON DELETE SET NULL,
  check_in_distance_m    double precision,
  check_in_status        text CHECK (check_in_status IN ('on_time','late')),
  late_minutes           integer NOT NULL DEFAULT 0,
  check_out_at           timestamptz,
  check_out_lat          double precision,
  check_out_lng          double precision,
  check_out_accuracy_m   double precision,
  check_out_selfie       text,
  check_out_location_id  uuid REFERENCES attendance_locations(id) ON DELETE SET NULL,
  check_out_distance_m   double precision,
  check_out_status       text CHECK (check_out_status IN ('on_time','early_leave')),
  early_leave_minutes    integer NOT NULL DEFAULT 0,
  work_minutes           integer NOT NULL DEFAULT 0,
  source                 text NOT NULL DEFAULT 'mobile' CHECK (source IN ('mobile','correction')),
  note                   text,
  created_at             timestamptz NOT NULL DEFAULT now(),
  updated_at             timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, employee_id, date)
);
CREATE INDEX ON attendance_records (company_id, date);
CREATE INDEX ON attendance_records (company_id, employee_id, date DESC);

CREATE TABLE attendance_corrections (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id   uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  employee_id  uuid NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
  date         date NOT NULL,
  check_in_at  timestamptz,
  check_out_at timestamptz,
  reason       text NOT NULL,
  status       text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected')),
  requested_by uuid REFERENCES accounts(id) ON DELETE SET NULL,
  reviewed_by  uuid REFERENCES accounts(id) ON DELETE SET NULL,
  reviewed_at  timestamptz,
  review_note  text,
  created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON attendance_corrections (company_id, status, created_at DESC);

ALTER TABLE attendance_locations ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON attendance_locations
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE holidays ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON holidays
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE attendance_records ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON attendance_records
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE attendance_corrections ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON attendance_corrections
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE attendance_corrections, attendance_records, holidays, attendance_locations;
