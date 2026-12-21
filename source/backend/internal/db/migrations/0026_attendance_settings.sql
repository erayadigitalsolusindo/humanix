-- +goose Up
-- Pengaturan presensi per perusahaan: wajib wajah + ambang kecocokan wajah SFace (cosine).
CREATE TABLE attendance_settings (
  company_id     uuid PRIMARY KEY REFERENCES companies(id) ON DELETE CASCADE,
  face_required  boolean NOT NULL DEFAULT false,
  face_threshold numeric(4,3) NOT NULL DEFAULT 0.363 CHECK (face_threshold BETWEEN 0.2 AND 0.9),
  updated_at     timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE attendance_settings ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON attendance_settings
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE attendance_settings;
