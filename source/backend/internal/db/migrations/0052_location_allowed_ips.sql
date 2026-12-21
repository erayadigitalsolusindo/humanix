-- +goose Up
-- HR-ATT-15: validasi presensi lewat IP (opsional). Kosong = tidak dicek. Isi = IP tunggal atau CIDR.
ALTER TABLE attendance_locations ADD COLUMN allowed_ips text[] NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE attendance_locations DROP COLUMN allowed_ips;
