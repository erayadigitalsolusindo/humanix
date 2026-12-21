-- +goose Up
-- Ikat satu perangkat per karyawan (HR-ATT-04): device_id diisi dari header X-Device-ID
-- saat presensi/daftar wajah pertama, lalu perangkat lain ditolak sampai HR mereset.
ALTER TABLE employees
  ADD COLUMN device_id text,
  ADD COLUMN device_bound_at timestamptz;

-- +goose Down
ALTER TABLE employees DROP COLUMN device_bound_at, DROP COLUMN device_id;
