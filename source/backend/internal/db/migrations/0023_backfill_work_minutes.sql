-- +goose Up
-- Hitung ulang durasi kerja lama: (pulang - masuk) - max(istirahat tercatat, istirahat terjadwal shift), minimal 0.
-- work_minutes hanya untuk tampilan/rekap (payroll tidak memakainya), jadi aman di-backfill.
UPDATE attendance_records r SET work_minutes = GREATEST(0, ROUND((EXTRACT(EPOCH FROM (r.check_out_at - r.check_in_at))
  - GREATEST(
      COALESCE((SELECT SUM(EXTRACT(EPOCH FROM (b.ended_at - b.started_at))) FROM attendance_breaks b
        WHERE b.company_id = r.company_id AND b.employee_id = r.employee_id AND b.date = r.date AND b.ended_at IS NOT NULL), 0),
      COALESCE((SELECT s.break_minutes * 60 FROM shifts s WHERE s.company_id = r.company_id
        AND s.id = COALESCE(r.shift_id, (SELECT e.shift_id FROM employees e WHERE e.id = r.employee_id))), 0)
    )) / 60)::int)
WHERE r.check_in_at IS NOT NULL AND r.check_out_at IS NOT NULL;

-- +goose Down
-- Data turunan; tidak dikembalikan.
SELECT 1;
