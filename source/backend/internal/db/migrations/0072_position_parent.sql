-- +goose Up
-- Jenjang jabatan di dalam satu departemen (jabatan atasan). Aturan satu departemen & tanpa lingkaran dicek di internal/org.
ALTER TABLE positions ADD COLUMN parent_id uuid REFERENCES positions(id) ON DELETE SET NULL CHECK (parent_id <> id);
CREATE INDEX ON positions (company_id, parent_id);

-- +goose Down
ALTER TABLE positions DROP COLUMN parent_id;
