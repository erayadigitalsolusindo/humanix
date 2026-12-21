-- +goose Up
-- WFH / bebas lokasi: presensi boleh di luar radius geofence bila karyawan atau departemennya diizinkan.
ALTER TABLE employees ADD COLUMN work_anywhere boolean NOT NULL DEFAULT false;
ALTER TABLE departments ADD COLUMN work_anywhere boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE departments DROP COLUMN work_anywhere;
ALTER TABLE employees DROP COLUMN work_anywhere;
