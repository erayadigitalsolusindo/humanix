package org

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/validate"
)

type Service struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

var hhmm = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

func isUnique(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// ---- Cabang ----

func (s *Service) ListBranches(ctx context.Context, companyID uuid.UUID) ([]Branch, error) {
	out := []Branch{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, code, name, COALESCE(address,''), timezone, latitude, longitude, geofence_radius_m, is_active, created_at FROM branches WHERE company_id = $1 ORDER BY name`, companyID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var b Branch
			if err := rows.Scan(&b.ID, &b.Code, &b.Name, &b.Address, &b.Timezone, &b.Latitude, &b.Longitude, &b.GeofenceRadiusM, &b.IsActive, &b.CreatedAt); err != nil {
				return err
			}
			out = append(out, b)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) CreateBranch(ctx context.Context, companyID, accountID uuid.UUID, in BranchInput) (Branch, error) {
	in.Code, in.Name = strings.TrimSpace(in.Code), strings.TrimSpace(in.Name)
	e := validate.Errors{}
	validate.Required(e, "code", in.Code)
	validate.Required(e, "name", in.Name)
	validate.MaxLen(e, "code", in.Code, 40)
	validate.MaxLen(e, "name", in.Name, 150)
	if in.GeofenceRadiusM != nil && *in.GeofenceRadiusM <= 0 {
		e.Add("geofence_radius_m", "harus lebih dari 0")
	}
	if !e.OK() {
		return Branch{}, &InputError{Fields: e}
	}
	if in.Timezone == "" {
		in.Timezone = "Asia/Jakarta"
	}
	var b Branch
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO branches (company_id, code, name, address, timezone, latitude, longitude, geofence_radius_m)
			VALUES ($1,$2,$3,NULLIF($4,''),$5,$6,$7,$8)
			RETURNING id, code, name, COALESCE(address,''), timezone, latitude, longitude, geofence_radius_m, is_active, created_at`,
			companyID, in.Code, in.Name, in.Address, in.Timezone, in.Latitude, in.Longitude, in.GeofenceRadiusM).
			Scan(&b.ID, &b.Code, &b.Name, &b.Address, &b.Timezone, &b.Latitude, &b.Longitude, &b.GeofenceRadiusM, &b.IsActive, &b.CreatedAt); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "org.branch.create", "branch", b.ID.String(), map[string]any{"code": b.Code})
	})
	if isUnique(err) {
		return Branch{}, ErrConflict
	}
	return b, err
}

// ---- Departemen ----

func (s *Service) ListDepartments(ctx context.Context, companyID uuid.UUID) ([]Department, error) {
	out := []Department{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, parent_id, code, name, is_active, work_anywhere, created_at FROM departments WHERE company_id = $1 ORDER BY name`, companyID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var d Department
			if err := rows.Scan(&d.ID, &d.ParentID, &d.Code, &d.Name, &d.IsActive, &d.WorkAnywhere, &d.CreatedAt); err != nil {
				return err
			}
			out = append(out, d)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) CreateDepartment(ctx context.Context, companyID, accountID uuid.UUID, in DepartmentInput) (Department, error) {
	in.Code, in.Name = strings.TrimSpace(in.Code), strings.TrimSpace(in.Name)
	e := validate.Errors{}
	validate.Required(e, "code", in.Code)
	validate.Required(e, "name", in.Name)
	validate.MaxLen(e, "code", in.Code, 40)
	validate.MaxLen(e, "name", in.Name, 150)
	if !e.OK() {
		return Department{}, &InputError{Fields: e}
	}
	var d Department
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if in.ParentID != nil {
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM departments WHERE company_id = $1 AND id = $2)`, companyID, *in.ParentID).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return ErrNotFound
			}
		}
		if err := tx.QueryRow(ctx, `INSERT INTO departments (company_id, parent_id, code, name) VALUES ($1,$2,$3,$4)
			RETURNING id, parent_id, code, name, is_active, work_anywhere, created_at`, companyID, in.ParentID, in.Code, in.Name).
			Scan(&d.ID, &d.ParentID, &d.Code, &d.Name, &d.IsActive, &d.WorkAnywhere, &d.CreatedAt); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "org.department.create", "department", d.ID.String(), map[string]any{"code": d.Code})
	})
	if isUnique(err) {
		return Department{}, ErrConflict
	}
	return d, err
}

// SetDepartmentWorkAnywhere mengizinkan/mencabut presensi bebas lokasi (WFH) untuk satu departemen.
func (s *Service) SetDepartmentWorkAnywhere(ctx context.Context, companyID, accountID, id uuid.UUID, on bool) (Department, error) {
	var d Department
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `UPDATE departments SET work_anywhere=$3 WHERE company_id=$1 AND id=$2
			RETURNING id, parent_id, code, name, is_active, work_anywhere, created_at`, companyID, id, on).
			Scan(&d.ID, &d.ParentID, &d.Code, &d.Name, &d.IsActive, &d.WorkAnywhere, &d.CreatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "org.department.work_anywhere", "department", id.String(), map[string]any{"work_anywhere": on})
	})
	return d, err
}

// ---- Jabatan ----

func (s *Service) ListPositions(ctx context.Context, companyID uuid.UUID) ([]Position, error) {
	out := []Position{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, department_id, code, name, is_active, created_at FROM positions WHERE company_id = $1 ORDER BY name`, companyID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var p Position
			if err := rows.Scan(&p.ID, &p.DepartmentID, &p.Code, &p.Name, &p.IsActive, &p.CreatedAt); err != nil {
				return err
			}
			out = append(out, p)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) CreatePosition(ctx context.Context, companyID, accountID uuid.UUID, in PositionInput) (Position, error) {
	in.Code, in.Name = strings.TrimSpace(in.Code), strings.TrimSpace(in.Name)
	e := validate.Errors{}
	validate.Required(e, "code", in.Code)
	validate.Required(e, "name", in.Name)
	validate.MaxLen(e, "code", in.Code, 40)
	validate.MaxLen(e, "name", in.Name, 150)
	if !e.OK() {
		return Position{}, &InputError{Fields: e}
	}
	var p Position
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if in.DepartmentID != nil {
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM departments WHERE company_id = $1 AND id = $2)`, companyID, *in.DepartmentID).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return ErrNotFound
			}
		}
		if err := tx.QueryRow(ctx, `INSERT INTO positions (company_id, department_id, code, name) VALUES ($1,$2,$3,$4)
			RETURNING id, department_id, code, name, is_active, created_at`, companyID, in.DepartmentID, in.Code, in.Name).
			Scan(&p.ID, &p.DepartmentID, &p.Code, &p.Name, &p.IsActive, &p.CreatedAt); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "org.position.create", "position", p.ID.String(), map[string]any{"code": p.Code})
	})
	if isUnique(err) {
		return Position{}, ErrConflict
	}
	return p, err
}

// ---- Shift ----

const shiftCols = `id, name, to_char(start_time,'HH24:MI'), to_char(end_time,'HH24:MI'), break_minutes, late_tolerance_minutes, crosses_midnight, work_days, is_active, created_at`

func shiftDest(sh *Shift) []any {
	return []any{&sh.ID, &sh.Name, &sh.StartTime, &sh.EndTime, &sh.BreakMinutes, &sh.LateToleranceMinutes, &sh.CrossesMidnight, &sh.WorkDays, &sh.IsActive, &sh.CreatedAt}
}

// SetShiftWorkDays mengubah hari kerja shift yang sudah ada.
func (s *Service) SetShiftWorkDays(ctx context.Context, companyID, accountID, id uuid.UUID, workDays []int) (Shift, error) {
	days, ok := normalizeWorkDays(workDays)
	if !ok {
		return Shift{}, &InputError{Fields: map[string]string{"work_days": "berisi angka 1 (Senin) sampai 7 (Minggu)"}}
	}
	var sh Shift
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `UPDATE shifts SET work_days=$3::smallint[] WHERE company_id=$1 AND id=$2 RETURNING `+shiftCols, companyID, id, days).Scan(shiftDest(&sh)...)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "org.shift.work_days", "shift", id.String(), map[string]any{"work_days": days})
	})
	return sh, err
}

func (s *Service) ListShifts(ctx context.Context, companyID uuid.UUID) ([]Shift, error) {
	out := []Shift{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+shiftCols+` FROM shifts WHERE company_id = $1 ORDER BY name`, companyID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var sh Shift
			if err := rows.Scan(shiftDest(&sh)...); err != nil {
				return err
			}
			out = append(out, sh)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) CreateShift(ctx context.Context, companyID, accountID uuid.UUID, in ShiftInput) (Shift, error) {
	in.Name = strings.TrimSpace(in.Name)
	e := validate.Errors{}
	validate.Required(e, "name", in.Name)
	validate.MaxLen(e, "name", in.Name, 100)
	if !hhmm.MatchString(in.StartTime) {
		e.Add("start_time", "format HH:MM")
	}
	if !hhmm.MatchString(in.EndTime) {
		e.Add("end_time", "format HH:MM")
	}
	if in.BreakMinutes < 0 {
		e.Add("break_minutes", "tidak boleh negatif")
	}
	if in.LateToleranceMinutes < 0 {
		e.Add("late_tolerance_minutes", "tidak boleh negatif")
	}
	days, ok := normalizeWorkDays(in.WorkDays)
	if !ok {
		e.Add("work_days", "berisi angka 1 (Senin) sampai 7 (Minggu)")
	}
	if !e.OK() {
		return Shift{}, &InputError{Fields: e}
	}
	var sh Shift
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO shifts (company_id, name, start_time, end_time, break_minutes, late_tolerance_minutes, work_days)
			VALUES ($1,$2,$3::time,$4::time,$5,$6,$7::smallint[])
			RETURNING `+shiftCols,
			companyID, in.Name, in.StartTime, in.EndTime, in.BreakMinutes, in.LateToleranceMinutes, days).
			Scan(shiftDest(&sh)...); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "org.shift.create", "shift", sh.ID.String(), map[string]any{"name": sh.Name})
	})
	if isUnique(err) {
		return Shift{}, ErrConflict
	}
	return sh, err
}

// ShiftByID dipakai modul absensi untuk menghitung terlambat/pulang cepat.
func (s *Service) ShiftByID(ctx context.Context, companyID, shiftID uuid.UUID) (Shift, error) {
	var sh Shift
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT `+shiftCols+` FROM shifts WHERE company_id = $1 AND id = $2`, companyID, shiftID).
			Scan(shiftDest(&sh)...)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Shift{}, ErrNotFound
	}
	return sh, err
}

// ---- Hari libur ----

func (s *Service) ListHolidays(ctx context.Context, companyID uuid.UUID, year int) ([]Holiday, error) {
	out := []Holiday{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, to_char(date,'YYYY-MM-DD'), name FROM holidays
			WHERE company_id = $1 AND ($2 = 0 OR extract(year FROM date) = $2) ORDER BY date`, companyID, year)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var h Holiday
			if err := rows.Scan(&h.ID, &h.Date, &h.Name); err != nil {
				return err
			}
			out = append(out, h)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) CreateHoliday(ctx context.Context, companyID, accountID uuid.UUID, in HolidayInput) (Holiday, error) {
	in.Name = strings.TrimSpace(in.Name)
	e := validate.Errors{}
	validate.Required(e, "name", in.Name)
	validate.MaxLen(e, "name", in.Name, 150)
	if _, err := time.Parse("2006-01-02", in.Date); err != nil {
		e.Add("date", "format YYYY-MM-DD")
	}
	if !e.OK() {
		return Holiday{}, &InputError{Fields: e}
	}
	var h Holiday
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO holidays (company_id, date, name) VALUES ($1,$2,$3)
			RETURNING id, to_char(date,'YYYY-MM-DD'), name`, companyID, in.Date, in.Name).Scan(&h.ID, &h.Date, &h.Name); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "org.holiday.create", "holiday", h.ID.String(), map[string]any{"date": h.Date})
	})
	if isUnique(err) {
		return Holiday{}, ErrConflict
	}
	return h, err
}

// ---- Lokasi presensi (geofence) ----

func (s *Service) ListLocations(ctx context.Context, companyID uuid.UUID) ([]Location, error) {
	out := []Location{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, branch_id, name, latitude, longitude, radius_m, is_active, created_at, allowed_ips FROM attendance_locations WHERE company_id = $1 ORDER BY name`, companyID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var l Location
			if err := rows.Scan(&l.ID, &l.BranchID, &l.Name, &l.Latitude, &l.Longitude, &l.RadiusM, &l.IsActive, &l.CreatedAt, &l.AllowedIPs); err != nil {
				return err
			}
			out = append(out, l)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) CreateLocation(ctx context.Context, companyID, accountID uuid.UUID, in LocationInput) (Location, error) {
	in.Name = strings.TrimSpace(in.Name)
	e := validate.Errors{}
	validate.Required(e, "name", in.Name)
	validate.MaxLen(e, "name", in.Name, 150)
	if in.Latitude < -90 || in.Latitude > 90 {
		e.Add("latitude", "harus antara -90 dan 90")
	}
	if in.Longitude < -180 || in.Longitude > 180 {
		e.Add("longitude", "harus antara -180 dan 180")
	}
	if in.RadiusM <= 0 {
		in.RadiusM = 100
	}
	if !e.OK() {
		return Location{}, &InputError{Fields: e}
	}
	var l Location
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if in.BranchID != nil {
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM branches WHERE company_id = $1 AND id = $2)`, companyID, *in.BranchID).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return ErrNotFound
			}
		}
		if err := tx.QueryRow(ctx, `INSERT INTO attendance_locations (company_id, branch_id, name, latitude, longitude, radius_m)
			VALUES ($1,$2,$3,$4,$5,$6)
			RETURNING id, branch_id, name, latitude, longitude, radius_m, is_active, created_at, allowed_ips`,
			companyID, in.BranchID, in.Name, in.Latitude, in.Longitude, in.RadiusM).
			Scan(&l.ID, &l.BranchID, &l.Name, &l.Latitude, &l.Longitude, &l.RadiusM, &l.IsActive, &l.CreatedAt, &l.AllowedIPs); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "org.attendance_location.create", "attendance_location", l.ID.String(), map[string]any{"name": l.Name})
	})
	return l, err
}

// ActiveLocations dipakai modul absensi untuk validasi geofence.
func (s *Service) ActiveLocations(ctx context.Context, companyID uuid.UUID) ([]Location, error) {
	out := []Location{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, branch_id, name, latitude, longitude, radius_m, is_active, created_at, allowed_ips FROM attendance_locations WHERE company_id = $1 AND is_active`, companyID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var l Location
			if err := rows.Scan(&l.ID, &l.BranchID, &l.Name, &l.Latitude, &l.Longitude, &l.RadiusM, &l.IsActive, &l.CreatedAt, &l.AllowedIPs); err != nil {
				return err
			}
			out = append(out, l)
		}
		return rows.Err()
	})
	return out, err
}
