package leave

import (
	"context"
	"errors"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/validate"
)

// Adjustment: penyesuaian saldo cuti (manual oleh HR atau hasil carry-over tahun sebelumnya).
type Adjustment struct {
	ID            uuid.UUID `json:"id"`
	EmployeeID    uuid.UUID `json:"employee_id"`
	EmployeeName  string    `json:"employee_name"`
	LeaveTypeID   uuid.UUID `json:"leave_type_id"`
	LeaveTypeName string    `json:"leave_type_name"`
	Year          int       `json:"year"`
	Kind          string    `json:"kind"`
	Days          float64   `json:"days"`
	ExpiresOn     *string   `json:"expires_on"`
	Note          string    `json:"note"`
	CreatedAt     time.Time `json:"created_at"`
}

type AdjustmentInput struct {
	EmployeeID  uuid.UUID `json:"employee_id"`
	LeaveTypeID uuid.UUID `json:"leave_type_id"`
	Year        int       `json:"year"`
	Days        float64   `json:"days"`
	Note        string    `json:"note"`
}

type CarryOverRule struct {
	MaxDays      float64 `json:"carry_over_max_days"`
	ExpiryMonths int     `json:"carry_over_expiry_months"`
}

// effectiveCarry: sisa bawaan hangus setelah expires; yang sudah terpakai sebelum hangus tetap dihitung.
func effectiveCarry(carry, usedBeforeExpiry float64, expires *time.Time, asOf time.Time) float64 {
	if expires == nil || !asOf.After(*expires) {
		return carry
	}
	return math.Min(carry, usedBeforeExpiry)
}

// carryDays: sisa tahun lalu yang boleh dibawa (dibatasi maks hari aturan jenis cuti).
func carryDays(remaining, maxDays float64) float64 {
	if remaining <= 0 || maxDays <= 0 {
		return 0
	}
	return math.Min(remaining, maxDays)
}

// extraDaysTx: tambahan jatah tahun `year` per tanggal asOf = penyesuaian manual + carry-over efektif.
func extraDaysTx(ctx context.Context, tx pgx.Tx, companyID, employeeID, typeID uuid.UUID, year int, asOf time.Time) (manual, carry float64, expires *string, err error) {
	if err = tx.QueryRow(ctx, `SELECT COALESCE(SUM(days) FILTER (WHERE kind='manual'),0)::float8 FROM leave_balance_adjustments
		WHERE company_id=$1 AND employee_id=$2 AND leave_type_id=$3 AND year=$4`, companyID, employeeID, typeID, year).Scan(&manual); err != nil {
		return
	}
	var raw float64
	var exp *time.Time
	err = tx.QueryRow(ctx, `SELECT days::float8, expires_on FROM leave_balance_adjustments
		WHERE company_id=$1 AND employee_id=$2 AND leave_type_id=$3 AND year=$4 AND kind='carry_over'`, companyID, employeeID, typeID, year).Scan(&raw, &exp)
	if errors.Is(err, pgx.ErrNoRows) {
		return manual, 0, nil, nil
	}
	if err != nil {
		return
	}
	var usedBefore float64
	if exp != nil && asOf.After(*exp) {
		if err = tx.QueryRow(ctx, `SELECT COALESCE(SUM(CASE r.duration WHEN 'full' THEN (LEAST(r.end_date, $5::date) - GREATEST(r.start_date, make_date($4,1,1)) + 1)::numeric WHEN 'half_am' THEN 0.5 WHEN 'half_pm' THEN 0.5 ELSE 0 END),0)::float8
			FROM leave_requests r WHERE r.company_id=$1 AND r.employee_id=$2 AND r.leave_type_id=$3 AND r.status='approved'
			  AND r.start_date <= $5::date AND r.end_date >= make_date($4,1,1)`, companyID, employeeID, typeID, year, *exp).Scan(&usedBefore); err != nil {
			return
		}
		s := exp.Format("2006-01-02")
		expires = &s
	} else if exp != nil {
		s := exp.Format("2006-01-02")
		expires = &s
	}
	return manual, effectiveCarry(raw, usedBefore, exp, asOf), expires, nil
}

// yearAsOf: tanggal acuan saldo tahun `year` untuk pengajuan mulai `start` (awal tahun bila pengajuan lintas tahun).
func yearAsOf(start time.Time, year int) time.Time {
	if start.Year() == year {
		return start
	}
	return time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
}

func (s *Service) SetCarryOverRule(ctx context.Context, companyID, accountID, typeID uuid.UUID, in CarryOverRule) (LeaveType, error) {
	e := validate.Errors{}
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
		err := tx.QueryRow(ctx, `UPDATE leave_types SET carry_over_max_days=$3, carry_over_expiry_months=$4 WHERE company_id=$1 AND id=$2
			RETURNING `+typeCols, companyID, typeID, in.MaxDays, in.ExpiryMonths).Scan(typeDest(&t)...)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrTypeNotFound
		}
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "leave.type.carry_over", "leave_type", typeID.String(), in)
	})
	return t, err
}

// ListAdjustments: penyesuaian saldo, opsional per karyawan dan/atau tahun.
func (s *Service) ListAdjustments(ctx context.Context, companyID uuid.UUID, employeeID *uuid.UUID, year int) ([]Adjustment, error) {
	out := []Adjustment{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT a.id, a.employee_id, e.name, a.leave_type_id, t.name, a.year, a.kind, a.days::float8, to_char(a.expires_on,'YYYY-MM-DD'), COALESCE(a.note,''), a.created_at
			FROM leave_balance_adjustments a JOIN employees e ON e.id=a.employee_id JOIN leave_types t ON t.id=a.leave_type_id
			WHERE a.company_id=$1 AND ($2::uuid IS NULL OR a.employee_id=$2) AND ($3 = 0 OR a.year=$3)
			ORDER BY a.year DESC, e.name, a.created_at DESC LIMIT 500`, companyID, employeeID, year)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var a Adjustment
			if err := rows.Scan(&a.ID, &a.EmployeeID, &a.EmployeeName, &a.LeaveTypeID, &a.LeaveTypeName, &a.Year, &a.Kind, &a.Days, &a.ExpiresOn, &a.Note, &a.CreatedAt); err != nil {
				return err
			}
			out = append(out, a)
		}
		return rows.Err()
	})
	return out, err
}

// CreateAdjustment: penyesuaian manual saldo oleh HR (positif menambah, negatif mengurangi), wajib catatan.
func (s *Service) CreateAdjustment(ctx context.Context, companyID, accountID uuid.UUID, in AdjustmentInput) (Adjustment, error) {
	in.Note = strings.TrimSpace(in.Note)
	e := validate.Errors{}
	if in.EmployeeID == uuid.Nil {
		e.Add("employee_id", "wajib diisi")
	}
	if in.LeaveTypeID == uuid.Nil {
		e.Add("leave_type_id", "wajib diisi")
	}
	if in.Year < 2000 || in.Year > 2100 {
		e.Add("year", "tahun tidak valid")
	}
	if in.Days == 0 || in.Days < -366 || in.Days > 366 || math.Round(in.Days*2) != in.Days*2 {
		e.Add("days", "bukan nol, kelipatan 0,5, antara -366 dan 366")
	}
	validate.Required(e, "note", in.Note)
	validate.MaxLen(e, "note", in.Note, 300)
	if !e.OK() {
		return Adjustment{}, &InputError{Fields: e}
	}
	var a Adjustment
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `INSERT INTO leave_balance_adjustments (company_id, employee_id, leave_type_id, year, kind, days, note, created_by)
			SELECT $1, e.id, t.id, $4, 'manual', $5, $6, $7 FROM employees e, leave_types t
			WHERE e.company_id=$1 AND e.id=$2 AND t.company_id=$1 AND t.id=$3
			RETURNING id, employee_id, leave_type_id, year, kind, days::float8, note, created_at`,
			companyID, in.EmployeeID, in.LeaveTypeID, in.Year, in.Days, in.Note, accountID).
			Scan(&a.ID, &a.EmployeeID, &a.LeaveTypeID, &a.Year, &a.Kind, &a.Days, &a.Note, &a.CreatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT (SELECT name FROM employees WHERE id=$1), (SELECT name FROM leave_types WHERE id=$2)`, a.EmployeeID, a.LeaveTypeID).Scan(&a.EmployeeName, &a.LeaveTypeName); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "leave.balance.adjust", "leave_balance_adjustment", a.ID.String(),
			map[string]any{"employee_id": a.EmployeeID, "leave_type_id": a.LeaveTypeID, "year": a.Year, "days": a.Days})
	})
	return a, err
}

// ProcessCarryOver membawa sisa cuti tahun `fromYear` ke tahun berikutnya untuk jenis cuti yang punya aturan carry-over.
// Idempoten: carry-over tahun tujuan dihitung ulang (diganti) setiap dijalankan. accountID nil = dijalankan worker.
func (s *Service) ProcessCarryOver(ctx context.Context, companyID uuid.UUID, accountID *uuid.UUID, fromYear int) (int, error) {
	if fromYear < 2000 || fromYear > 2100 {
		return 0, &InputError{Fields: validate.Errors{"year": "tahun tidak valid"}}
	}
	toYear := fromYear + 1
	yearEnd := time.Date(fromYear, 12, 31, 0, 0, 0, 0, time.UTC)
	count := 0
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		type pair struct {
			emp, typ uuid.UUID
			quota    float64
			rule     CarryOverRule
		}
		rows, err := tx.Query(ctx, `SELECT e.id, t.id, t.annual_quota_days::float8, t.carry_over_max_days::float8, t.carry_over_expiry_months
			FROM employees e CROSS JOIN leave_types t
			WHERE e.company_id=$1 AND t.company_id=$1 AND e.status='active' AND t.is_active AND t.annual_quota_days > 0
			  AND e.join_date <= make_date($2,12,31)`, companyID, fromYear)
		if err != nil {
			return err
		}
		var pairs []pair
		for rows.Next() {
			var p pair
			if err := rows.Scan(&p.emp, &p.typ, &p.quota, &p.rule.MaxDays, &p.rule.ExpiryMonths); err != nil {
				rows.Close()
				return err
			}
			pairs = append(pairs, p)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, p := range pairs {
			if _, err := tx.Exec(ctx, `DELETE FROM leave_balance_adjustments WHERE company_id=$1 AND employee_id=$2 AND leave_type_id=$3 AND year=$4 AND kind='carry_over'`,
				companyID, p.emp, p.typ, toYear); err != nil {
				return err
			}
			if p.rule.MaxDays <= 0 {
				continue
			}
			used, err := usedDaysInYear(ctx, tx, companyID, p.emp, p.typ, fromYear, nil)
			if err != nil {
				return err
			}
			manual, carry, _, err := extraDaysTx(ctx, tx, companyID, p.emp, p.typ, fromYear, yearEnd)
			if err != nil {
				return err
			}
			days := carryDays(p.quota+manual+carry-used, p.rule.MaxDays)
			if days <= 0 {
				continue
			}
			var expires *time.Time
			if p.rule.ExpiryMonths > 0 {
				d := time.Date(toYear, time.Month(1+p.rule.ExpiryMonths), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, -1)
				expires = &d
			}
			if _, err := tx.Exec(ctx, `INSERT INTO leave_balance_adjustments (company_id, employee_id, leave_type_id, year, kind, days, expires_on, note, created_by)
				VALUES ($1,$2,$3,$4,'carry_over',$5,$6,$7,$8)`, companyID, p.emp, p.typ, toYear, days, expires, "Sisa cuti "+strconv.Itoa(fromYear), accountID); err != nil {
				return err
			}
			count++
		}
		if accountID == nil && count == 0 {
			return nil // worker harian tanpa perubahan: jangan memenuhi log
		}
		return activity.Log(ctx, tx, companyID, accountID, "leave.carry_over", "company", companyID.String(), map[string]any{"from_year": fromYear, "rows": count})
	})
	return count, err
}
