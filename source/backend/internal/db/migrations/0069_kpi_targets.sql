-- +goose Up
-- KPI berbasis target: skor dihitung dari realisasi terhadap target, bisa diambil otomatis dari presensi/tugas,
-- dan indikator bisa dibatasi ke departemen/jabatan. target NULL = skor diisi manual (perilaku lama).
ALTER TABLE kpi_indicators
  ADD COLUMN target        numeric(14,2) CHECK (target >= 0),
  ADD COLUMN direction     text NOT NULL DEFAULT 'higher' CHECK (direction IN ('higher','lower')),
  ADD COLUMN source        text NOT NULL DEFAULT 'manual' CHECK (source IN ('manual','attendance','punctuality','tasks')),
  ADD COLUMN department_id uuid REFERENCES departments(id) ON DELETE SET NULL,
  ADD COLUMN position_id   uuid REFERENCES positions(id) ON DELETE SET NULL,
  ADD CONSTRAINT kpi_indicators_auto_target CHECK (target IS NOT NULL OR source = 'manual'),
  ADD CONSTRAINT kpi_indicators_target_positive CHECK (target > 0 OR direction = 'lower');

-- Salinan definisi saat penilaian, supaya nilai lama tidak berubah bila target indikator diubah.
ALTER TABLE kpi_evaluation_items
  ADD COLUMN unit      text,
  ADD COLUMN target    numeric(14,2),
  ADD COLUMN actual    numeric(14,2),
  ADD COLUMN direction text NOT NULL DEFAULT 'higher' CHECK (direction IN ('higher','lower')),
  ADD COLUMN source    text NOT NULL DEFAULT 'manual' CHECK (source IN ('manual','attendance','punctuality','tasks'));

-- +goose Down
ALTER TABLE kpi_evaluation_items DROP COLUMN unit, DROP COLUMN target, DROP COLUMN actual, DROP COLUMN direction, DROP COLUMN source;
ALTER TABLE kpi_indicators DROP CONSTRAINT kpi_indicators_auto_target, DROP CONSTRAINT kpi_indicators_target_positive,
  DROP COLUMN target, DROP COLUMN direction, DROP COLUMN source, DROP COLUMN department_id, DROP COLUMN position_id;
