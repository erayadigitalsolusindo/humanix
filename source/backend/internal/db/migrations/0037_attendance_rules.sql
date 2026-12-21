-- +goose Up
-- HR-ATT-07 aturan presensi: denda keterlambatan (dipotong payroll) dan presensi pulang otomatis oleh worker.
ALTER TABLE attendance_settings
  ADD COLUMN late_fine_per_event         bigint  NOT NULL DEFAULT 0  CHECK (late_fine_per_event >= 0),
  ADD COLUMN late_fine_per_minute        bigint  NOT NULL DEFAULT 0  CHECK (late_fine_per_minute >= 0),
  ADD COLUMN auto_checkout               boolean NOT NULL DEFAULT false,
  ADD COLUMN auto_checkout_grace_minutes integer NOT NULL DEFAULT 60 CHECK (auto_checkout_grace_minutes BETWEEN 0 AND 720),
  ADD COLUMN max_work_hours              integer NOT NULL DEFAULT 12 CHECK (max_work_hours BETWEEN 1 AND 24);

-- Penanda presensi pulang yang ditutup otomatis (bukan oleh karyawan).
ALTER TABLE attendance_records ADD COLUMN check_out_auto boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE attendance_records DROP COLUMN check_out_auto;
ALTER TABLE attendance_settings
  DROP COLUMN late_fine_per_event, DROP COLUMN late_fine_per_minute, DROP COLUMN auto_checkout,
  DROP COLUMN auto_checkout_grace_minutes, DROP COLUMN max_work_hours;
