-- +goose Up
-- Hari kerja per shift (ISO: 1=Senin .. 7=Minggu). Dipakai kalender ESS dan potongan alpa payroll.
ALTER TABLE shifts ADD COLUMN work_days smallint[] NOT NULL DEFAULT '{1,2,3,4,5}'
  CHECK (cardinality(work_days) BETWEEN 1 AND 7 AND work_days <@ '{1,2,3,4,5,6,7}'::smallint[]);

-- +goose Down
ALTER TABLE shifts DROP COLUMN work_days;
