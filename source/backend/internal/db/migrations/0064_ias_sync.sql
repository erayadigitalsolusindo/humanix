-- +goose Up
-- Pengiriman akses dan logout ke IAS (internal/integration/ias/sync.go).
-- ias_sync_error: alasan pengiriman terakhir gagal, untuk ditampilkan; NULL = belum dicoba atau berhasil.
ALTER TABLE company_members ADD COLUMN ias_sync_error text;

-- ias_company_id: sesi ini pernah membuka IAS lewat akses perusahaan itu. Diisi saat kode OIDC ditukar dan dihapus
-- setelah sesi dicabut dan IAS menjawab; jadi sesi tercabut yang kolom ini masih terisi = IAS belum diberi tahu.
-- ias_logout_at: sesi tetap aktif tetapi sesi IAS-nya harus berakhir (ganti sandi sendiri).
ALTER TABLE auth_sessions
  ADD COLUMN ias_company_id uuid REFERENCES companies(id) ON DELETE SET NULL,
  ADD COLUMN ias_logout_at timestamptz;
CREATE INDEX auth_sessions_ias_idx ON auth_sessions (ias_company_id) WHERE ias_company_id IS NOT NULL;

-- +goose Down
ALTER TABLE auth_sessions DROP COLUMN ias_logout_at, DROP COLUMN ias_company_id;
ALTER TABLE company_members DROP COLUMN ias_sync_error;
