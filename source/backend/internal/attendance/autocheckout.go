package attendance

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/org"
	"eraya-hr/backend/internal/platform/clock"
)

// autoCheckoutTimes menghitung jam pulang otomatis dan batas waktu tutupnya.
// Dengan shift: pulang = akhir shift, ditutup setelah akhir shift + grace. Tanpa shift: masuk + max_work_hours.
// Keduanya dibatasi masuk + max_work_hours agar presensi tidak terbuka melebihi batas jam kerja.
func autoCheckoutTimes(date string, checkIn time.Time, sh *org.Shift, st Settings) (out, deadline time.Time) {
	limit := checkIn.Add(time.Duration(st.MaxWorkHours) * time.Hour)
	if sh == nil {
		return limit, limit
	}
	jak := clock.Jakarta()
	h, m := parseHHMM(sh.EndTime)
	day, _ := time.ParseInLocation("2006-01-02", date, jak)
	if sh.CrossesMidnight {
		day = day.AddDate(0, 0, 1)
	}
	end := time.Date(day.Year(), day.Month(), day.Day(), h, m, 0, 0, jak)
	out, deadline = end, end.Add(time.Duration(st.AutoCheckoutGraceMinutes)*time.Minute)
	if out.Before(checkIn) {
		out = checkIn
	}
	if limit.Before(out) {
		out = limit
	}
	if limit.Before(deadline) {
		deadline = limit
	}
	return out, deadline
}

// AutoCheckout menutup presensi yang belum pulang setelah batas waktunya (dipanggil worker per perusahaan).
// Mengembalikan jumlah presensi yang ditutup; perusahaan dengan auto_checkout=false dilewati.
func (s *Service) AutoCheckout(ctx context.Context, companyID uuid.UUID, now time.Time) (int, error) {
	closed := 0
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		st, err := loadSettingsTx(ctx, tx, companyID)
		if err != nil || !st.AutoCheckout {
			return err
		}
		type openRec struct {
			employeeID uuid.UUID
			date       string
			checkIn    time.Time
			shiftID    *uuid.UUID
		}
		// Batasi 7 hari ke belakang agar data lama yang memang dibiarkan terbuka tidak diubah massal.
		rows, err := tx.Query(ctx, `SELECT r.employee_id, to_char(r.date,'YYYY-MM-DD'), r.check_in_at, COALESCE(r.shift_id, e.shift_id)
			FROM attendance_records r JOIN employees e ON e.id=r.employee_id
			WHERE r.company_id=$1 AND r.check_in_at IS NOT NULL AND r.check_out_at IS NULL AND r.date >= ($2::date - 7)
			FOR UPDATE OF r SKIP LOCKED`, companyID, now.In(clock.Jakarta()).Format("2006-01-02"))
		if err != nil {
			return err
		}
		var recs []openRec
		for rows.Next() {
			var r openRec
			if err := rows.Scan(&r.employeeID, &r.date, &r.checkIn, &r.shiftID); err != nil {
				rows.Close()
				return err
			}
			recs = append(recs, r)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, r := range recs {
			sh, err := shiftInfoTx(ctx, tx, companyID, r.shiftID)
			if err != nil {
				return err
			}
			out, deadline := autoCheckoutTimes(r.date, r.checkIn, sh, st)
			if now.Before(deadline) {
				continue
			}
			if _, err := tx.Exec(ctx, `UPDATE attendance_breaks SET ended_at=GREATEST($1, started_at) WHERE company_id=$2 AND employee_id=$3 AND ended_at IS NULL`, out, companyID, r.employeeID); err != nil {
				return err
			}
			brk, err := breakTotalTx(ctx, tx, companyID, r.employeeID, r.date)
			if err != nil {
				return err
			}
			if sh != nil {
				brk = max(brk, time.Duration(sh.BreakMinutes)*time.Minute)
			}
			if _, err := tx.Exec(ctx, `UPDATE attendance_records SET check_out_at=$4, check_out_status='on_time', early_leave_minutes=0, work_minutes=$5, check_out_auto=true, updated_at=now()
				WHERE company_id=$1 AND employee_id=$2 AND date=$3::date AND check_out_at IS NULL`,
				companyID, r.employeeID, r.date, out, workMinutes(r.checkIn, out, brk)); err != nil {
				return err
			}
			// Sesi live tracking & kunjungan klien yang masih terbuka ikut diakhiri pada jam pulang otomatis.
			if _, err := tx.Exec(ctx, `UPDATE client_visits SET left_at=GREATEST($3, arrived_at),
				duration_min=GREATEST(0, ROUND(EXTRACT(EPOCH FROM (GREATEST($3, arrived_at)-arrived_at))/60))::int
				WHERE company_id=$1 AND employee_id=$2 AND left_at IS NULL`, companyID, r.employeeID, out); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE tracking_sessions SET status='ended', end_at=GREATEST($3, start_at)
				WHERE company_id=$1 AND employee_id=$2 AND status='active'`, companyID, r.employeeID, out); err != nil {
				return err
			}
			if err := activity.Log(ctx, tx, companyID, nil, "attendance.auto_checkout", "employee", r.employeeID.String(), map[string]any{"date": r.date, "check_out_at": out}); err != nil {
				return err
			}
			closed++
		}
		return nil
	})
	return closed, err
}
