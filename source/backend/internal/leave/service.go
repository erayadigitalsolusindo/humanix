package leave

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/approval"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/employee"
	"eraya-hr/backend/internal/notify"
	"eraya-hr/backend/internal/platform/clock"
	"eraya-hr/backend/internal/platform/validate"
)

type Service struct {
	pool   *pgxpool.Pool
	emp    *employee.Service
	mailer *notify.Mailer
}

func New(pool *pgxpool.Pool, empSvc *employee.Service) *Service {
	return &Service{pool: pool, emp: empSvc}
}

// SetMailer memasang pengirim email notifikasi (opsional).
func (s *Service) SetMailer(m *notify.Mailer) { s.mailer = m }

func isUnique(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

var defaultTypes = []LeaveTypeInput{
	{Code: "CT", Name: "Cuti Tahunan", AnnualQuotaDays: 12},
	{Code: "CH", Name: "Cuti Melahirkan/Khusus", AnnualQuotaDays: 0, RequiresAttachment: true},
	{Code: "IZ", Name: "Izin / Sakit", AnnualQuotaDays: 0},
}

// ensureDefaultTypes mengisi jenis cuti bawaan bila perusahaan belum punya.
func (s *Service) ensureDefaultTypes(ctx context.Context, companyID uuid.UUID) error {
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM leave_types WHERE company_id=$1`, companyID).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return nil
		}
		for _, t := range defaultTypes {
			if _, err := tx.Exec(ctx, `INSERT INTO leave_types (company_id, code, name, annual_quota_days, requires_attachment) VALUES ($1,$2,$3,$4,$5)`,
				companyID, t.Code, t.Name, t.AnnualQuotaDays, t.RequiresAttachment); err != nil {
				return err
			}
		}
		return nil
	})
}

const typeCols = `id, code, name, annual_quota_days, requires_attachment, is_active, carry_over_max_days::float8, carry_over_expiry_months`

func typeDest(t *LeaveType) []any {
	return []any{&t.ID, &t.Code, &t.Name, &t.AnnualQuotaDays, &t.RequiresAttachment, &t.IsActive, &t.CarryOverMaxDays, &t.CarryOverExpiryMonths}
}

func (s *Service) ListTypes(ctx context.Context, companyID uuid.UUID) ([]LeaveType, error) {
	if err := s.ensureDefaultTypes(ctx, companyID); err != nil {
		return nil, err
	}
	out := []LeaveType{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+typeCols+` FROM leave_types WHERE company_id=$1 AND is_active ORDER BY code`, companyID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var t LeaveType
			if err := rows.Scan(typeDest(&t)...); err != nil {
				return err
			}
			out = append(out, t)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) CreateType(ctx context.Context, companyID uuid.UUID, in LeaveTypeInput) (LeaveType, error) {
	in.Code, in.Name = strings.ToUpper(strings.TrimSpace(in.Code)), strings.TrimSpace(in.Name)
	e := validate.Errors{}
	validate.Required(e, "code", in.Code)
	validate.Required(e, "name", in.Name)
	validate.MaxLen(e, "code", in.Code, 20)
	validate.MaxLen(e, "name", in.Name, 100)
	if in.AnnualQuotaDays < 0 {
		e.Add("annual_quota_days", "tidak boleh negatif")
	}
	if in.MaxDays < 0 || in.MaxDays > 366 {
		e.Add("carry_over_max_days", "antara 0 dan 366 hari")
	}
	if in.ExpiryMonths < 0 || in.ExpiryMonths > 12 {
		e.Add("carry_over_expiry_months", "antara 0 dan 12 bulan")
	}
	if !e.OK() {
		return LeaveType{}, &InputError{Fields: e}
	}
	var t LeaveType
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `INSERT INTO leave_types (company_id, code, name, annual_quota_days, requires_attachment, carry_over_max_days, carry_over_expiry_months) VALUES ($1,$2,$3,$4,$5,$6,$7)
			RETURNING `+typeCols,
			companyID, in.Code, in.Name, in.AnnualQuotaDays, in.RequiresAttachment, in.MaxDays, in.ExpiryMonths).
			Scan(typeDest(&t)...)
	})
	if isUnique(err) {
		return LeaveType{}, ErrConflict
	}
	return t, err
}

// Balances menghitung saldo cuti tahunan (jatah - dipakai dari pengajuan disetujui).
func (s *Service) Balances(ctx context.Context, companyID, employeeID uuid.UUID, year int) ([]Balance, error) {
	if year == 0 {
		year = clock.Now().In(clock.Jakarta()).Year()
	}
	if err := s.ensureDefaultTypes(ctx, companyID); err != nil {
		return nil, err
	}
	out := []Balance{}
	today := clock.Now().In(clock.Jakarta())
	asOf := time.Date(year, today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	if year < today.Year() {
		asOf = time.Date(year, 12, 31, 0, 0, 0, 0, time.UTC)
	} else if year > today.Year() {
		asOf = time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT t.id, t.code, t.name, t.annual_quota_days,
			COALESCE((SELECT SUM(`+usedExpr("$3")+`)
				FROM leave_requests r WHERE r.company_id=t.company_id AND r.employee_id=$2 AND r.leave_type_id=t.id AND r.status='approved'
				  AND r.start_date <= make_date($3,12,31) AND r.end_date >= make_date($3,1,1)),0)
			FROM leave_types t WHERE t.company_id=$1 AND t.is_active ORDER BY t.code`, companyID, employeeID, year)
		if err != nil {
			return err
		}
		for rows.Next() {
			var b Balance
			b.Year = year
			if err := rows.Scan(&b.LeaveTypeID, &b.Code, &b.Name, &b.EntitlementDays, &b.UsedDays); err != nil {
				rows.Close()
				return err
			}
			out = append(out, b)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for i := range out {
			b := &out[i]
			var err error
			if b.AdjustmentDays, b.CarryOverDays, b.CarryOverExpiresOn, err = extraDaysTx(ctx, tx, companyID, employeeID, b.LeaveTypeID, year, asOf); err != nil {
				return err
			}
			b.RemainingDays = b.EntitlementDays + b.AdjustmentDays + b.CarryOverDays - b.UsedDays
		}
		return nil
	})
	return out, err
}

// BalancesForAccount memakai penautan akun ke karyawan (ESS mobile).
func (s *Service) BalancesForAccount(ctx context.Context, companyID, accountID uuid.UUID) ([]Balance, error) {
	ref, err := s.emp.ResolveForAccount(ctx, companyID, accountID)
	if err != nil {
		return nil, err
	}
	return s.Balances(ctx, companyID, ref.ID, 0)
}

const reqCols = `r.id, r.employee_id, e.name, r.leave_type_id, lt.name, to_char(r.start_date,'YYYY-MM-DD'), to_char(r.end_date,'YYYY-MM-DD'), r.days,
	r.duration, to_char(r.permit_time,'HH24:MI'), r.reason, r.status, COALESCE(r.review_note,''), r.created_at`

// reqDest: tujuan Scan untuk reqCols; ChargeDays dihitung setelah scan lewat fillCharge.
func reqDest(r *Request) []any {
	return []any{&r.ID, &r.EmployeeID, &r.EmployeeName, &r.LeaveTypeID, &r.LeaveTypeName, &r.StartDate, &r.EndDate, &r.Days,
		&r.Duration, &r.PermitTime, &r.Reason, &r.Status, &r.ReviewNote, &r.CreatedAt}
}

func fillCharge(r *Request) {
	switch r.Duration {
	case "half_am", "half_pm":
		r.ChargeDays = 0.5
	case "late_arrival", "early_leave":
		r.ChargeDays = 0
	default:
		r.ChargeDays = float64(r.Days)
	}
}

// usedExpr: ekspresi SQL pemakaian kuota per pengajuan r untuk tahun di parameter yr (lihat chargeDays).
func usedExpr(yr string) string {
	return `CASE r.duration WHEN 'full' THEN (LEAST(r.end_date, make_date(` + yr + `,12,31)) - GREATEST(r.start_date, make_date(` + yr + `,1,1)) + 1)::numeric
		WHEN 'half_am' THEN 0.5 WHEN 'half_pm' THEN 0.5 ELSE 0 END`
}

// overlapSQL: bentrok bila tanggal beririsan dan salah satunya sehari penuh atau durasinya sama
// (pagi + sore di tanggal yang sama, atau izin telat + pulang cepat, boleh berdampingan).
const overlapSQL = `start_date <= $4::date AND end_date >= $3::date AND (duration='full' OR $5='full' OR duration=$5)`

func inclusiveDays(start, end time.Time) int {
	return int(end.Sub(start).Hours()/24) + 1
}

// yearPortionDays menghitung bagian hari cuti yang jatuh di tahun tertentu.
func yearPortionDays(start, end time.Time, year int) int {
	ys := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
	ye := time.Date(year, 12, 31, 0, 0, 0, 0, time.UTC)
	if start.After(ye) || end.Before(ys) {
		return 0
	}
	if start.Before(ys) {
		start = ys
	}
	if end.After(ye) {
		end = ye
	}
	return inclusiveDays(start, end)
}

// usedDaysInYear menjumlahkan pemakaian cuti approved pada satu tahun kalender (bagian yang jatuh di tahun itu).
func usedDaysInYear(ctx context.Context, tx pgx.Tx, companyID, employeeID, typeID uuid.UUID, year int, excludeID *uuid.UUID) (float64, error) {
	var used float64
	err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(`+usedExpr("$4")+`),0)
		FROM leave_requests r
		WHERE r.company_id=$1 AND r.employee_id=$2 AND r.leave_type_id=$3 AND r.status='approved'
		  AND ($5::uuid IS NULL OR r.id<>$5)
		  AND r.start_date <= make_date($4,12,31) AND r.end_date >= make_date($4,1,1)`,
		companyID, employeeID, typeID, year, excludeID).Scan(&used)
	return used, err
}

// CreateRequest membuat pengajuan cuti/izin. Bila EmployeeID kosong, dipakai karyawan milik akun.
func (s *Service) CreateRequest(ctx context.Context, companyID, accountID uuid.UUID, in RequestInput) (Request, error) {
	in.Reason = strings.TrimSpace(in.Reason)
	e := validate.Errors{}
	validate.Required(e, "reason", in.Reason)
	validate.MaxLen(e, "reason", in.Reason, 500)
	sd, errS := time.Parse("2006-01-02", in.StartDate)
	ed, errE := time.Parse("2006-01-02", in.EndDate)
	if errS != nil {
		e.Add("start_date", "format YYYY-MM-DD")
	}
	if errE != nil {
		e.Add("end_date", "format YYYY-MM-DD")
	}
	if errS == nil && errE == nil && ed.Before(sd) {
		e.Add("end_date", "tidak boleh sebelum start_date")
	}
	if in.LeaveTypeID == uuid.Nil {
		e.Add("leave_type_id", "wajib diisi")
	}
	in.Duration, in.PermitTime = strings.TrimSpace(in.Duration), strings.TrimSpace(in.PermitTime)
	if in.Duration == "" {
		in.Duration = "full"
	}
	if !durations[in.Duration] {
		e.Add("duration", "nilai tidak dikenal")
	} else if in.Duration != "full" && in.StartDate != in.EndDate {
		e.Add("end_date", "izin setengah hari / terlambat / pulang cepat hanya untuk satu tanggal")
	}
	if in.Duration == "late_arrival" || in.Duration == "early_leave" {
		if _, err := time.Parse("15:04", in.PermitTime); err != nil {
			e.Add("permit_time", "wajib diisi dengan format HH:MM")
		}
	} else {
		in.PermitTime = ""
	}
	if !e.OK() {
		return Request{}, &InputError{Fields: e}
	}
	days := inclusiveDays(sd, ed)

	var employeeID uuid.UUID
	if in.EmployeeID != nil {
		employeeID = *in.EmployeeID
	} else {
		ref, err := s.emp.ResolveForAccount(ctx, companyID, accountID)
		if err != nil {
			return Request{}, err
		}
		employeeID = ref.ID
	}
	if err := s.ensureDefaultTypes(ctx, companyID); err != nil {
		return Request{}, err
	}

	var req Request
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM employees WHERE company_id=$1 AND id=$2 AND status='active')`, companyID, employeeID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return employee.ErrNotFound
		}
		var quota float64
		var typeName string
		err := tx.QueryRow(ctx, `SELECT name, annual_quota_days FROM leave_types WHERE company_id=$1 AND id=$2 AND is_active`, companyID, in.LeaveTypeID).Scan(&typeName, &quota)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrTypeNotFound
		}
		if err != nil {
			return err
		}
		// Bentrok tanggal dengan pengajuan pending/approved.
		var overlap bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM leave_requests WHERE company_id=$1 AND employee_id=$2 AND status IN ('pending','approved') AND `+overlapSQL+`)`,
			companyID, employeeID, in.StartDate, in.EndDate, in.Duration).Scan(&overlap); err != nil {
			return err
		}
		if overlap {
			return ErrOverlap
		}
		if quota > 0 {
			for y := sd.Year(); y <= ed.Year(); y++ {
				used, err := usedDaysInYear(ctx, tx, companyID, employeeID, in.LeaveTypeID, y, nil)
				if err != nil {
					return err
				}
				manual, carry, _, err := extraDaysTx(ctx, tx, companyID, employeeID, in.LeaveTypeID, y, yearAsOf(sd, y))
				if err != nil {
					return err
				}
				if used+chargeDays(in.Duration, sd, ed, y) > quota+manual+carry {
					return ErrInsufficientQuota
				}
			}
		}
		err = tx.QueryRow(ctx, `INSERT INTO leave_requests (company_id, employee_id, leave_type_id, start_date, end_date, days, reason, requested_by, duration, permit_time)
			VALUES ($1,$2,$3,$4::date,$5::date,$6,$7,$8,$9,NULLIF($10,'')::time)
			RETURNING id, employee_id, leave_type_id, to_char(start_date,'YYYY-MM-DD'), to_char(end_date,'YYYY-MM-DD'), days, duration, to_char(permit_time,'HH24:MI'), reason, status, COALESCE(review_note,''), created_at`,
			companyID, employeeID, in.LeaveTypeID, in.StartDate, in.EndDate, days, in.Reason, accountID, in.Duration, in.PermitTime).
			Scan(&req.ID, &req.EmployeeID, &req.LeaveTypeID, &req.StartDate, &req.EndDate, &req.Days, &req.Duration, &req.PermitTime, &req.Reason, &req.Status, &req.ReviewNote, &req.CreatedAt)
		if err != nil {
			return err
		}
		req.LeaveTypeName = typeName
		fillCharge(&req)
		if err := tx.QueryRow(ctx, `SELECT name FROM employees WHERE id=$1`, employeeID).Scan(&req.EmployeeName); err != nil {
			return err
		}
		summary := fmt.Sprintf("%s %s s.d. %s (%d hari): %s", typeName, req.StartDate, req.EndDate, days, in.Reason)
		if in.Duration != "full" {
			summary = fmt.Sprintf("%s %s (%s): %s", typeName, req.StartDate, strings.TrimSpace(durationLabel[in.Duration]+" "+in.PermitTime), in.Reason)
		}
		if err := approval.Start(ctx, tx, companyID, approval.TypeLeave, req.ID, employeeID, summary); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "leave.request.create", "leave_request", req.ID.String(), map[string]any{"employee_id": employeeID, "days": days})
	})
	return req, err
}

// ListRequests: all=true mengembalikan semua pengajuan perusahaan; false hanya milik akun.
func (s *Service) ListRequests(ctx context.Context, companyID, accountID uuid.UUID, all bool, status string) ([]Request, error) {
	var ownID uuid.UUID
	if !all {
		ref, err := s.emp.ResolveForAccount(ctx, companyID, accountID)
		if err != nil {
			return nil, err
		}
		ownID = ref.ID
	}
	out := []Request{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var ownParam *uuid.UUID
		if ownID != uuid.Nil {
			ownParam = &ownID
		}
		var statusParam *string
		if status != "" {
			statusParam = &status
		}
		rows, err := tx.Query(ctx, `SELECT `+reqCols+`
			FROM leave_requests r JOIN employees e ON e.id=r.employee_id JOIN leave_types lt ON lt.id=r.leave_type_id
			WHERE r.company_id=$1 AND ($2::uuid IS NULL OR r.employee_id=$2) AND ($3::text IS NULL OR r.status=$3)
			ORDER BY r.created_at DESC LIMIT 200`, companyID, ownParam, statusParam)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r Request
			if err := rows.Scan(reqDest(&r)...); err != nil {
				return err
			}
			fillCharge(&r)
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

// ListRange: pengajuan yang beririsan dengan from..to (YYYY-MM-DD), untuk API eksternal.
func (s *Service) ListRange(ctx context.Context, companyID uuid.UUID, from, to string, employeeID *uuid.UUID, status string, limit, offset int) ([]Request, error) {
	out := []Request{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT r.id, r.employee_id, e.name, r.leave_type_id, lt.name, to_char(r.start_date,'YYYY-MM-DD'), to_char(r.end_date,'YYYY-MM-DD'), r.days, r.reason, r.status, COALESCE(r.review_note,''), r.created_at
			FROM leave_requests r JOIN employees e ON e.id=r.employee_id JOIN leave_types lt ON lt.id=r.leave_type_id
			WHERE r.company_id=$1 AND r.start_date <= $3::date AND r.end_date >= $2::date
			  AND ($4::uuid IS NULL OR r.employee_id=$4) AND ($5::text = '' OR r.status=$5)
			ORDER BY r.start_date DESC, e.name, r.id LIMIT $6 OFFSET $7`, companyID, from, to, employeeID, status, limit, offset)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r Request
			if err := rows.Scan(&r.ID, &r.EmployeeID, &r.EmployeeName, &r.LeaveTypeID, &r.LeaveTypeName, &r.StartDate, &r.EndDate, &r.Days, &r.Reason, &r.Status, &r.ReviewNote, &r.CreatedAt); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

// Review menyetujui atau menolak pengajuan (hanya yang masih pending).
// Dengan alur bertingkat, persetujuan tahap non-akhir hanya mencatat tahap; status tetap pending.
func (s *Service) Review(ctx context.Context, companyID, requestID uuid.UUID, a approval.Actor, approve bool, note string) (Request, error) {
	accountID := a.AccountID
	status := "rejected"
	if approve {
		status = "approved"
	}
	var req Request
	var empEmail string
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var cur string
		var empID, typeID uuid.UUID
		var startDate, endDate string
		var days int
		var duration string
		err := tx.QueryRow(ctx, `SELECT status, employee_id, leave_type_id, to_char(start_date,'YYYY-MM-DD'), to_char(end_date,'YYYY-MM-DD'), days, duration FROM leave_requests WHERE company_id=$1 AND id=$2 FOR UPDATE`, companyID, requestID).
			Scan(&cur, &empID, &typeID, &startDate, &endDate, &days, &duration)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if cur != "pending" {
			return ErrNotPending
		}
		done, err := approval.Decide(ctx, tx, companyID, a, approval.TypeLeave, requestID, approve, note)
		if err != nil {
			return err
		}
		if done {
			if approve {
				// Validasi ulang saat approval: bentrok dengan cuti approved lain dan sisa kuota.
				var overlap bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM leave_requests WHERE company_id=$1 AND employee_id=$2 AND status='approved' AND id<>$6 AND `+overlapSQL+`)`,
					companyID, empID, startDate, endDate, duration, requestID).Scan(&overlap); err != nil {
					return err
				}
				if overlap {
					return ErrOverlap
				}
				var quota float64
				if err := tx.QueryRow(ctx, `SELECT annual_quota_days FROM leave_types WHERE company_id=$1 AND id=$2`, companyID, typeID).Scan(&quota); err != nil {
					return err
				}
				if quota > 0 {
					sdt, _ := time.Parse("2006-01-02", startDate)
					edt, _ := time.Parse("2006-01-02", endDate)
					for y := sdt.Year(); y <= edt.Year(); y++ {
						used, err := usedDaysInYear(ctx, tx, companyID, empID, typeID, y, &requestID)
						if err != nil {
							return err
						}
						manual, carry, _, err := extraDaysTx(ctx, tx, companyID, empID, typeID, y, yearAsOf(sdt, y))
						if err != nil {
							return err
						}
						if used+chargeDays(duration, sdt, edt, y) > quota+manual+carry {
							return ErrInsufficientQuota
						}
					}
				}
			}
			if _, err := tx.Exec(ctx, `UPDATE leave_requests SET status=$1, reviewed_by=$2, reviewed_at=now(), review_note=NULLIF($3,'') WHERE company_id=$4 AND id=$5`,
				status, accountID, strings.TrimSpace(note), companyID, requestID); err != nil {
				return err
			}
			if err := activity.Log(ctx, tx, companyID, &accountID, "leave.request."+status, "leave_request", requestID.String(), map[string]any{"employee_id": empID, "days": days}); err != nil {
				return err
			}
			_ = tx.QueryRow(ctx, `SELECT COALESCE(email,'') FROM employees WHERE id=$1`, empID).Scan(&empEmail)
		}
		return tx.QueryRow(ctx, `SELECT `+reqCols+`
			FROM leave_requests r JOIN employees e ON e.id=r.employee_id JOIN leave_types lt ON lt.id=r.leave_type_id WHERE r.company_id=$1 AND r.id=$2`, companyID, requestID).
			Scan(reqDest(&req)...)
	})
	fillCharge(&req)
	if err == nil && s.mailer != nil && strings.TrimSpace(empEmail) != "" {
		desc := fmt.Sprintf("Pengajuan cuti %s s.d. %s (%d hari) telah %s.", req.StartDate, req.EndDate, req.Days, status)
		if strings.TrimSpace(req.ReviewNote) != "" {
			desc += " Catatan: " + req.ReviewNote + "."
		}
		s.mailer.SendBestEffort(empEmail, "Status pengajuan cuti: "+status, "Halo "+req.EmployeeName+",\n\n"+desc+"\n\n— Eraya HR")
	}
	return req, err
}

// PendingCount dipakai dasbor HR.
func (s *Service) PendingCount(ctx context.Context, companyID uuid.UUID) (int, error) {
	var n int
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*) FROM leave_requests WHERE company_id=$1 AND status='pending'`, companyID).Scan(&n)
	})
	return n, err
}

// PendingCorrectionCount dihitung di sini? Tidak: dasbor memanggil attendance.
var _ = isUnique

// CancelMine membatalkan cuti pending milik karyawan akun ini; tahap approval pending ikut cancelled.
func (s *Service) CancelMine(ctx context.Context, companyID, accountID, requestID uuid.UUID) (Request, error) {
	ref, err := s.emp.ResolveForAccount(ctx, companyID, accountID)
	if err != nil {
		return Request{}, err
	}
	var req Request
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var cur string
		err := tx.QueryRow(ctx, `SELECT status FROM leave_requests WHERE company_id=$1 AND id=$2 AND employee_id=$3 FOR UPDATE`, companyID, requestID, ref.ID).Scan(&cur)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if cur != "pending" {
			return ErrNotPending
		}
		if _, err := tx.Exec(ctx, `UPDATE leave_requests SET status='cancelled' WHERE company_id=$1 AND id=$2`, companyID, requestID); err != nil {
			return err
		}
		if err := approval.Cancel(ctx, tx, companyID, approval.TypeLeave, requestID); err != nil {
			return err
		}
		if err := activity.Log(ctx, tx, companyID, &accountID, "leave.request.cancel", "leave_request", requestID.String(), map[string]any{"employee_id": ref.ID}); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT `+reqCols+`
			FROM leave_requests r JOIN employees e ON e.id=r.employee_id JOIN leave_types lt ON lt.id=r.leave_type_id WHERE r.company_id=$1 AND r.id=$2`, companyID, requestID).
			Scan(reqDest(&req)...)
	})
	fillCharge(&req)
	return req, err
}
