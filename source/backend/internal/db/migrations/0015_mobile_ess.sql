-- +goose Up
-- ESS mobile: batalkan pengajuan sendiri, lampiran koreksi presensi, pengumuman perusahaan.

ALTER TABLE overtime_requests DROP CONSTRAINT overtime_requests_status_check;
ALTER TABLE overtime_requests ADD CONSTRAINT overtime_requests_status_check CHECK (status IN ('pending','approved','rejected','cancelled'));
ALTER TABLE reimbursements DROP CONSTRAINT reimbursements_status_check;
ALTER TABLE reimbursements ADD CONSTRAINT reimbursements_status_check CHECK (status IN ('pending','approved','rejected','cancelled'));
ALTER TABLE attendance_corrections DROP CONSTRAINT attendance_corrections_status_check;
ALTER TABLE attendance_corrections ADD CONSTRAINT attendance_corrections_status_check CHECK (status IN ('pending','approved','rejected','cancelled'));

-- Bukti koreksi: data URL gambar (seperti selfie presensi).
ALTER TABLE attendance_corrections ADD COLUMN attachment text;

CREATE TABLE announcements (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id  uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  title       text NOT NULL,
  body        text NOT NULL DEFAULT '',
  starts_on   date,
  ends_on     date,
  is_active   boolean NOT NULL DEFAULT true,
  created_by  uuid REFERENCES accounts(id) ON DELETE SET NULL,
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now(),
  CHECK (ends_on IS NULL OR starts_on IS NULL OR ends_on >= starts_on)
);
CREATE INDEX ON announcements (company_id, is_active, starts_on);

ALTER TABLE announcements ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON announcements
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE announcements;
ALTER TABLE attendance_corrections DROP COLUMN attachment;
