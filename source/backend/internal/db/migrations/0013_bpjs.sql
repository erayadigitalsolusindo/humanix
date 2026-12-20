-- +goose Up
-- F3 BPJS: parameter iuran per perusahaan + ringkasan iuran per item payroll.

CREATE TABLE bpjs_settings (
  company_id   uuid PRIMARY KEY REFERENCES companies(id) ON DELETE CASCADE,
  jkk_rate     numeric(4,2) NOT NULL DEFAULT 0.24 CHECK (jkk_rate IN (0.24, 0.54, 0.89, 1.27, 1.74)),
  kes_wage_cap bigint NOT NULL DEFAULT 12000000 CHECK (kes_wage_cap > 0),
  jp_wage_cap  bigint NOT NULL DEFAULT 10547400 CHECK (jp_wage_cap > 0),
  updated_at   timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE bpjs_settings ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON bpjs_settings
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- bpjs_company: seluruh iuran porsi perusahaan (beban, tidak memotong gaji).
-- bpjs_premium: porsi perusahaan JKK + JKM + BPJS Kesehatan (penambah bruto PPh 21).
-- pension_deduction: porsi karyawan JHT + JP (pengurang neto PPh 21 tahunan).
ALTER TABLE payroll_items
  ADD COLUMN bpjs_company      bigint NOT NULL DEFAULT 0,
  ADD COLUMN bpjs_premium      bigint NOT NULL DEFAULT 0,
  ADD COLUMN pension_deduction bigint NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE payroll_items DROP COLUMN bpjs_company, DROP COLUMN bpjs_premium, DROP COLUMN pension_deduction;
DROP TABLE bpjs_settings;
