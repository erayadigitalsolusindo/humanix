-- +goose Up
-- HR-EMP-04: dokumen karyawan (KTP, NPWP, ijazah, kontrak, sertifikat, ...). Isi berkas = data URL (gambar/PDF), maks ±3 MB.
CREATE TABLE employee_documents (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id  uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  employee_id uuid NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
  doc_type    text NOT NULL CHECK (doc_type IN ('ktp','npwp','kk','ijazah','kontrak','sertifikat','bpjs','lainnya')),
  title       text NOT NULL,
  doc_number  text NOT NULL DEFAULT '',
  issued_on   date,
  expires_on  date,
  notes       text NOT NULL DEFAULT '',
  file_name   text NOT NULL,
  content     text NOT NULL,
  size_bytes  integer NOT NULL DEFAULT 0,
  created_by  uuid REFERENCES accounts(id) ON DELETE SET NULL,
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now(),
  CHECK (expires_on IS NULL OR issued_on IS NULL OR expires_on >= issued_on)
);
CREATE INDEX ON employee_documents (company_id, employee_id, doc_type);
CREATE INDEX ON employee_documents (company_id, expires_on) WHERE expires_on IS NOT NULL;

-- HR-EMP-05: data keluarga & tanggungan (informasi PTKP / BPJS; tidak mengubah hitung payroll).
CREATE TABLE employee_family_members (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id    uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  employee_id   uuid NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
  name          text NOT NULL,
  relation      text NOT NULL CHECK (relation IN ('spouse','child','parent','sibling','other')),
  nik           text NOT NULL DEFAULT '',
  birth_date    date,
  gender        text NOT NULL DEFAULT '' CHECK (gender IN ('','male','female')),
  is_dependent  boolean NOT NULL DEFAULT false,
  bpjs_covered  boolean NOT NULL DEFAULT false,
  notes         text NOT NULL DEFAULT '',
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON employee_family_members (company_id, employee_id);

ALTER TABLE employee_documents ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON employee_documents
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE employee_family_members ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON employee_family_members
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE employee_family_members, employee_documents;
