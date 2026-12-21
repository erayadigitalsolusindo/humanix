-- +goose Up
-- HR-LV-05: izin setengah hari / terlambat / pulang cepat. Satu tanggal saja untuk durasi selain 'full'.
-- Pemakaian kuota: full = jumlah hari, half_am/half_pm = 0,5, late_arrival/early_leave = 0.
ALTER TABLE leave_requests
  ADD COLUMN duration text NOT NULL DEFAULT 'full' CHECK (duration IN ('full','half_am','half_pm','late_arrival','early_leave')),
  ADD COLUMN permit_time time,
  ADD CONSTRAINT leave_requests_partial_single_day CHECK (duration = 'full' OR start_date = end_date),
  ADD CONSTRAINT leave_requests_permit_time CHECK (duration NOT IN ('late_arrival','early_leave') OR permit_time IS NOT NULL);

-- +goose Down
ALTER TABLE leave_requests DROP CONSTRAINT leave_requests_permit_time, DROP CONSTRAINT leave_requests_partial_single_day,
  DROP COLUMN permit_time, DROP COLUMN duration;
