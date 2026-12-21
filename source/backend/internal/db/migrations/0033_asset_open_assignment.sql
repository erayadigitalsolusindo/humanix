-- +goose Up
-- Satu aset hanya boleh punya satu riwayat serah terima yang masih terbuka.
CREATE UNIQUE INDEX asset_assignments_one_open_key ON asset_assignments (company_id, asset_id) WHERE returned_at IS NULL;

-- +goose Down
DROP INDEX asset_assignments_one_open_key;
