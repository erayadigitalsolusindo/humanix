-- +goose Up
-- Rekrutmen (HR-EMP-07): lowongan, pelamar, dan tahapan seleksi sampai diterima jadi karyawan.
CREATE TABLE recruitment_vacancies (
  id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id        uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  title             text NOT NULL,
  department_id     uuid REFERENCES departments(id) ON DELETE SET NULL,
  position_id       uuid REFERENCES positions(id) ON DELETE SET NULL,
  employment_status text NOT NULL DEFAULT 'permanent' CHECK (employment_status IN ('permanent','contract','intern','daily')),
  description       text,
  headcount         integer NOT NULL DEFAULT 1 CHECK (headcount BETWEEN 1 AND 100),
  status            text NOT NULL DEFAULT 'open' CHECK (status IN ('draft','open','closed')),
  opened_at         date NOT NULL DEFAULT current_date,
  closed_at         date,
  created_by        uuid REFERENCES accounts(id) ON DELETE SET NULL,
  created_at        timestamptz NOT NULL DEFAULT now(),
  updated_at        timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON recruitment_vacancies (company_id, status, opened_at DESC);

CREATE TABLE recruitment_applicants (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id  uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  vacancy_id  uuid NOT NULL REFERENCES recruitment_vacancies(id) ON DELETE CASCADE,
  name        text NOT NULL,
  email       text,
  phone       text,
  source      text,
  stage       text NOT NULL DEFAULT 'screening' CHECK (stage IN ('screening','interview','test','offered','hired','rejected')),
  applied_at  date NOT NULL DEFAULT current_date,
  note        text,
  employee_id uuid REFERENCES employees(id) ON DELETE SET NULL,
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX recruitment_applicants_vacancy_email_key
  ON recruitment_applicants (company_id, vacancy_id, lower(email)) WHERE email IS NOT NULL;
CREATE INDEX ON recruitment_applicants (company_id, vacancy_id, applied_at DESC);
CREATE INDEX ON recruitment_applicants (company_id, stage);

ALTER TABLE recruitment_vacancies ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON recruitment_vacancies
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE recruitment_applicants ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON recruitment_applicants
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE recruitment_applicants, recruitment_vacancies;
