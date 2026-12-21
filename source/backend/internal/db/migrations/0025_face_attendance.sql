-- +goose Up
-- Absensi wajah (F3): templat embedding SFace 128 dimensi per karyawan, terenkripsi AES-256-GCM (SECRET_KEY).
-- Foto wajah tidak disimpan di tabel ini. Data biometrik (UU PDP): butuh persetujuan, dihapus saat karyawan keluar.
CREATE TABLE face_templates (
  company_id  uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  employee_id uuid NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
  template    bytea NOT NULL,
  consent_at  timestamptz NOT NULL,
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (company_id, employee_id)
);

ALTER TABLE face_templates ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON face_templates
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- Karyawan dinonaktifkan (keluar) → templat wajahnya dihapus otomatis (UU PDP: retensi sesuai tujuan).
-- +goose StatementBegin
CREATE FUNCTION delete_face_on_inactive() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  DELETE FROM face_templates WHERE company_id = NEW.company_id AND employee_id = NEW.id;
  RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER employees_delete_face AFTER UPDATE OF status ON employees
  FOR EACH ROW WHEN (NEW.status = 'inactive' AND OLD.status IS DISTINCT FROM 'inactive')
  EXECUTE FUNCTION delete_face_on_inactive();

-- Skor kemiripan wajah saat presensi (cosine SFace), untuk audit sengketa.
ALTER TABLE attendance_records
  ADD COLUMN check_in_face_score real,
  ADD COLUMN check_out_face_score real;

-- +goose Down
DROP TRIGGER employees_delete_face ON employees;
DROP FUNCTION delete_face_on_inactive();
ALTER TABLE attendance_records DROP COLUMN check_in_face_score, DROP COLUMN check_out_face_score;
DROP TABLE face_templates;
