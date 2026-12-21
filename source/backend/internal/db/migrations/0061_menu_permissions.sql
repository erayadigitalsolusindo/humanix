-- +goose Up
-- Izin dipecah per menu. Peran yang sudah ada mendapat izin modul baru dari modul asalnya
-- (aksi yang sama, hanya aksi yang berlaku di modul baru), jadi tidak ada yang kehilangan akses.
INSERT INTO role_permissions (role_id, company_id, module, action)
SELECT rp.role_id, rp.company_id, m.target, rp.action
FROM role_permissions rp
JOIN (VALUES
  ('employees',  'employee_fields', ARRAY['create','edit','delete']),
  ('employees',  'assets',          ARRAY['view','create','edit','delete']),
  ('employees',  'kpi',             ARRAY['view','edit','delete']),
  ('employees',  'recruitment',     ARRAY['view','create','edit','delete']),
  ('attendance', 'tracking',        ARRAY['view','edit','approve']),
  ('attendance', 'tasks',           ARRAY['view','edit']),
  ('payroll',    'petty_cash',      ARRAY['view','create','approve']),
  ('payroll',    'reports',         ARRAY['view','approve']),
  ('payroll',    'tax_withholders', ARRAY['view','edit']),
  ('settings',   'announcements',   ARRAY['view','edit']),
  ('settings',   'ias',             ARRAY['view','edit']),
  ('settings',   'api_clients',     ARRAY['view','edit'])
) AS m(src, target, actions) ON rp.module = m.src AND rp.action = ANY(m.actions)
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM role_permissions WHERE module IN
  ('employee_fields','assets','kpi','recruitment','tracking','tasks','petty_cash','reports','tax_withholders','announcements','ias','api_clients');
