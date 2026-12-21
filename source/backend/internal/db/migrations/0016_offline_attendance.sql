-- +goose Up
-- Presensi offline: dicatat di perangkat saat tanpa sinyal, dikirim belakangan dengan waktu rekam (captured_at).
ALTER TABLE attendance_records DROP CONSTRAINT attendance_records_source_check;
ALTER TABLE attendance_records ADD CONSTRAINT attendance_records_source_check CHECK (source IN ('mobile','mobile_offline','correction'));

-- +goose Down
UPDATE attendance_records SET source = 'mobile' WHERE source = 'mobile_offline';
ALTER TABLE attendance_records DROP CONSTRAINT attendance_records_source_check;
ALTER TABLE attendance_records ADD CONSTRAINT attendance_records_source_check CHECK (source IN ('mobile','correction'));
