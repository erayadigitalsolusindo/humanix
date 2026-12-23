-- +goose Up
-- Akses aplikasi per anggota: hr dan/atau ias; kosong = tanpa akses. Anggota lama tetap punya hr.
-- ias_sync_pending: perubahan akses/peran IAS yang belum dikirim ke IAS.
ALTER TABLE company_members
  ADD COLUMN apps text[] NOT NULL DEFAULT '{hr}' CHECK (apps <@ ARRAY['hr','ias'] AND array_position(apps, NULL) IS NULL),
  ADD COLUMN ias_role text,
  ADD COLUMN ias_sync_pending boolean NOT NULL DEFAULT false;

-- Hanya owner yang boleh mengubah; auditor melihat. Peran lain diberi lewat editor peran oleh owner.
INSERT INTO role_permissions (role_id, company_id, module, action)
SELECT r.id, r.company_id, 'app_access', a.action
FROM roles r JOIN (VALUES ('owner', 'view'), ('owner', 'edit'), ('auditor', 'view')) AS a(role, action) ON a.role = r.name
WHERE r.is_system
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM role_permissions WHERE module = 'app_access';
ALTER TABLE company_members DROP COLUMN apps, DROP COLUMN ias_role, DROP COLUMN ias_sync_pending;
