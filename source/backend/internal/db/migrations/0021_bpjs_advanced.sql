-- +goose Up
-- F3 BPJS lanjutan: dasar upah minimum (UMK), batas usia JP, dan anggota keluarga tambahan BPJS Kesehatan.
-- Hanya kolom baru di tabel tenant lama; policy RLS yang ada tetap berlaku.

-- min_wage: UMK/UMP yang berlaku untuk perusahaan; 0 = belum diatur (dasar upah apa adanya).
-- jp_max_age: usia pensiun JP (PP 45/2015 Pasal 15: 56 th, naik 1 th tiap 3 th sejak 2019 sampai 65).
ALTER TABLE bpjs_settings
  ADD COLUMN min_wage   bigint NOT NULL DEFAULT 0 CHECK (min_wage >= 0),
  ADD COLUMN jp_max_age int    NOT NULL DEFAULT 59 CHECK (jp_max_age BETWEEN 56 AND 65);

-- Jumlah anggota keluarga tambahan BPJS Kesehatan (di luar 5 orang tanggungan), iuran 1% per orang dipotong dari karyawan.
ALTER TABLE employees
  ADD COLUMN bpjs_family_extra int NOT NULL DEFAULT 0 CHECK (bpjs_family_extra BETWEEN 0 AND 10);

-- +goose Down
ALTER TABLE employees DROP COLUMN bpjs_family_extra;
ALTER TABLE bpjs_settings DROP COLUMN min_wage, DROP COLUMN jp_max_age;
