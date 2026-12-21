-- +goose Up
-- Live tracking F4: sesi, titik rute (jarak tempuh), kunjungan klien, dan insentif payroll.
CREATE TABLE tracking_sessions (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id  uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  employee_id uuid NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
  start_at    timestamptz NOT NULL DEFAULT now(),
  end_at      timestamptz,
  status      text NOT NULL DEFAULT 'active' CHECK (status IN ('active','ended')),
  device_id   text,
  distance_m  double precision NOT NULL DEFAULT 0 CHECK (distance_m >= 0),
  last_lat    double precision,
  last_lng    double precision,
  last_at     timestamptz,
  created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX tracking_sessions_active_employee_key ON tracking_sessions (company_id, employee_id) WHERE status = 'active';
CREATE INDEX ON tracking_sessions (company_id, start_at DESC);
CREATE INDEX ON tracking_sessions (company_id, employee_id, start_at DESC);

CREATE TABLE tracking_points (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id   uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  session_id   uuid NOT NULL REFERENCES tracking_sessions(id) ON DELETE CASCADE,
  employee_id  uuid NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
  latitude     double precision NOT NULL CHECK (latitude BETWEEN -90 AND 90),
  longitude    double precision NOT NULL CHECK (longitude BETWEEN -180 AND 180),
  accuracy_m   double precision NOT NULL DEFAULT 0 CHECK (accuracy_m >= 0),
  speed_mps    double precision,
  heading      double precision,
  is_mock      boolean NOT NULL DEFAULT false,
  recorded_at  timestamptz NOT NULL,
  created_at   timestamptz NOT NULL DEFAULT now(),
  UNIQUE (session_id, recorded_at)
);
CREATE INDEX ON tracking_points (company_id, employee_id, recorded_at DESC);
CREATE INDEX ON tracking_points (session_id, recorded_at);

CREATE TABLE client_visits (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id   uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  employee_id  uuid NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
  client_id    uuid REFERENCES clients(id) ON DELETE SET NULL,
  session_id   uuid REFERENCES tracking_sessions(id) ON DELETE SET NULL,
  latitude     double precision,
  longitude    double precision,
  arrived_at   timestamptz NOT NULL DEFAULT now(),
  left_at      timestamptz,
  duration_min integer CHECK (duration_min IS NULL OR duration_min >= 0),
  notes        text,
  created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON client_visits (company_id, employee_id, arrived_at DESC);
CREATE INDEX ON client_visits (company_id, session_id);

CREATE TABLE tracking_settings (
  company_id          uuid PRIMARY KEY REFERENCES companies(id) ON DELETE CASCADE,
  incentive_per_km    bigint NOT NULL DEFAULT 0 CHECK (incentive_per_km >= 0),
  incentive_per_visit bigint NOT NULL DEFAULT 0 CHECK (incentive_per_visit >= 0),
  updated_at          timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE tracking_sessions ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON tracking_sessions
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE tracking_points ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON tracking_points
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE client_visits ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON client_visits
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE tracking_settings ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON tracking_settings
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE tracking_settings, client_visits, tracking_points, tracking_sessions;
