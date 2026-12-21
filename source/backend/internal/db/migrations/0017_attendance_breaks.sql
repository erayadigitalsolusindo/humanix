-- +goose Up
-- Istirahat di sela jam kerja (ibadah, makan, dll.), agar atasan/HR tahu karyawan sedang apa.
CREATE TABLE attendance_breaks (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id  uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  employee_id uuid NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
  date        date NOT NULL,
  reason      text NOT NULL CHECK (reason IN ('ibadah','makan','pribadi','lainnya')),
  note        text,
  started_at  timestamptz NOT NULL DEFAULT now(),
  ended_at    timestamptz,
  created_at  timestamptz NOT NULL DEFAULT now(),
  CHECK (ended_at IS NULL OR ended_at >= started_at)
);
CREATE INDEX ON attendance_breaks (company_id, employee_id, date);
-- Satu istirahat terbuka per karyawan.
CREATE UNIQUE INDEX attendance_breaks_open ON attendance_breaks (company_id, employee_id) WHERE ended_at IS NULL;

ALTER TABLE attendance_breaks ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON attendance_breaks
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE attendance_breaks;
