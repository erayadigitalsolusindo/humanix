-- +goose Up
-- RBAC per perusahaan + log aktivitas append-only.
-- roles, role_permissions, activity_log = tabel bertenant (RLS).
-- company_members = tabel direktori (tanpa RLS; difilter company_id/account_id di service).

CREATE TABLE roles (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  name       text NOT NULL,
  is_system  boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX roles_company_name_key ON roles (company_id, lower(name));

CREATE TABLE role_permissions (
  role_id    uuid NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  module     text NOT NULL,
  action     text NOT NULL,
  PRIMARY KEY (role_id, module, action)
);
CREATE INDEX ON role_permissions (company_id);

CREATE TABLE company_members (
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  account_id uuid NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
  role_id    uuid NOT NULL REFERENCES roles(id) ON DELETE RESTRICT,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (company_id, account_id)
);
CREATE INDEX ON company_members (account_id);

CREATE TABLE activity_log (
  id               bigserial PRIMARY KEY,
  company_id       uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  actor_account_id uuid,                     -- NULL = sistem
  action           text NOT NULL,
  entity_type      text NOT NULL,
  entity_id        text,
  detail           jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at       timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON activity_log (company_id, created_at DESC);

ALTER TABLE roles ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON roles
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE role_permissions ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON role_permissions
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE activity_log ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON activity_log
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);
-- Append-only: aplikasi hanya boleh INSERT/SELECT.
REVOKE UPDATE, DELETE ON activity_log FROM eraya_hr_app;

-- +goose Down
DROP TABLE activity_log, company_members, role_permissions, roles;
