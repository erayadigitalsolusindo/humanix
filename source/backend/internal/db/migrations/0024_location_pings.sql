-- +goose Up
-- Live tracking: titik lokasi berkala dari aplikasi, hanya selama karyawan sudah absen masuk dan belum pulang.
-- Data lokasi pribadi (UU PDP): disimpan maks 30 hari (dihapus saat ping baru masuk).
CREATE TABLE location_pings (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id  uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  employee_id uuid NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
  latitude    double precision NOT NULL CHECK (latitude BETWEEN -90 AND 90),
  longitude   double precision NOT NULL CHECK (longitude BETWEEN -180 AND 180),
  accuracy_m  double precision NOT NULL DEFAULT 0 CHECK (accuracy_m >= 0),
  captured_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON location_pings (company_id, employee_id, captured_at DESC);

ALTER TABLE location_pings ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON location_pings
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE location_pings;
