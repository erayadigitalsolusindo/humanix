-- +goose Up
-- Whitelabel: satu merek untuk seluruh instalasi. Tabel direktori (tanpa RLS), selalu tepat satu baris.
-- Teks kosong / gambar NULL = tampilan bawaan. ias_sync_pending / ias_sync_error: sama dengan companies.
CREATE TABLE app_brand (
  id               boolean PRIMARY KEY DEFAULT true CHECK (id),
  name             text NOT NULL DEFAULT '',
  color            text NOT NULL DEFAULT '' CHECK (color ~ '^(#[0-9a-f]{6})?$'),
  headline         text NOT NULL DEFAULT '',
  tagline          text NOT NULL DEFAULT '',
  login_style      text NOT NULL DEFAULT '' CHECK (login_style IN ('', 'hospital')), -- panel kiri login: umum | rumah sakit
  hide_sso         boolean NOT NULL DEFAULT false,
  hide_docs        boolean NOT NULL DEFAULT false,
  whatsapp         text NOT NULL DEFAULT '',
  email            text NOT NULL DEFAULT '',
  terms_url        text NOT NULL DEFAULT '',
  privacy_url      text NOT NULL DEFAULT '',
  logo             bytea,
  favicon          bytea,
  login_bg         bytea,
  updated_at       timestamptz NOT NULL DEFAULT now(),
  ias_sync_pending boolean NOT NULL DEFAULT false,
  ias_sync_error   text
);
-- Instalasi yang sudah berjalan memakai panel rumah sakit; instalasi baru mulai dari panel umum.
INSERT INTO app_brand (login_style) SELECT CASE WHEN EXISTS (SELECT 1 FROM organizations) THEN 'hospital' ELSE '' END;
REVOKE INSERT, DELETE, TRUNCATE ON app_brand FROM eraya_hr_app;

-- +goose Down
DROP TABLE app_brand;
