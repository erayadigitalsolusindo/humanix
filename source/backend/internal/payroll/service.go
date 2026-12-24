package payroll

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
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
	"eraya-hr/backend/internal/integration/ias"
	"eraya-hr/backend/internal/notify"
	"eraya-hr/backend/internal/org"
	"eraya-hr/backend/internal/platform/clock"
	"eraya-hr/backend/internal/platform/money"
	"eraya-hr/backend/internal/platform/validate"
)

type Service struct {
	pool     *pgxpool.Pool
	emp      *employee.Service
	ias      *ias.Client   // kredensial environment (fallback)
	iasStore *ias.Store    // kredensial per perusahaan dari DB
	owner    *pgxpool.Pool // hanya untuk webhook IAS (tanpa tenant); koneksi pemilik
	mailer   *notify.Mailer
}

// SetMailer memasang pengirim email notifikasi (opsional).
func (s *Service) SetMailer(m *notify.Mailer) { s.mailer = m }

func New(pool *pgxpool.Pool, emp *employee.Service, iasClient *ias.Client, iasStore *ias.Store, owner *pgxpool.Pool) *Service {
	return &Service{pool: pool, emp: emp, ias: iasClient, iasStore: iasStore, owner: owner}
}

// iasFor memilih klien IAS perusahaan (DB) atau klien environment.
func (s *Service) iasFor(ctx context.Context, companyID uuid.UUID) (*ias.Client, error) {
	if s.iasStore != nil {
		return s.iasStore.ClientFor(ctx, companyID)
	}
	return s.ias, nil
}

func isUnique(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func parseUUIDPtr(s string) *uuid.UUID {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	id, err := uuid.Parse(s)
	if err != nil {
		return nil
	}
	return &id
}

func inputErr(fields map[string]string) error { return &InputError{Fields: fields} }

// ---- Komponen gaji ----

var defaultComponents = []ComponentInput{
	{Code: "GP", Name: "Gaji Pokok", Type: "earning"},
	{Code: "TJ", Name: "Tunjangan Tetap", Type: "earning"},
	{Code: "LM", Name: "Uang Lembur", Type: "earning"},
	{Code: "PD", Name: "Potongan Lain", Type: "deduction"},
}

// ensureDefaults membuat komponen gaji bawaan bila perusahaan belum punya.
func (s *Service) ensureDefaults(ctx context.Context, companyID uuid.UUID) error {
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM payroll_components WHERE company_id=$1`, companyID).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return nil
		}
		for i, c := range defaultComponents {
			taxable := c.Type == "earning"
			if _, err := tx.Exec(ctx, `INSERT INTO payroll_components (company_id, code, name, type, is_fixed, is_taxable, sort_order) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
				companyID, c.Code, c.Name, c.Type, true, taxable, i+1); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) ListComponents(ctx context.Context, companyID uuid.UUID) ([]Component, error) {
	if err := s.ensureDefaults(ctx, companyID); err != nil {
		return nil, err
	}
	out := []Component{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, code, name, type, is_fixed, is_taxable, sort_order, is_active FROM payroll_components WHERE company_id=$1 ORDER BY sort_order, code`, companyID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var c Component
			if err := rows.Scan(&c.ID, &c.Code, &c.Name, &c.Type, &c.IsFixed, &c.IsTaxable, &c.SortOrder, &c.IsActive); err != nil {
				return err
			}
			out = append(out, c)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) CreateComponent(ctx context.Context, companyID, accountID uuid.UUID, in ComponentInput) (Component, error) {
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	in.Name = strings.TrimSpace(in.Name)
	e := validate.Errors{}
	validate.Required(e, "code", in.Code)
	validate.Required(e, "name", in.Name)
	validate.MaxLen(e, "code", in.Code, 20)
	validate.MaxLen(e, "name", in.Name, 100)
	if in.Type != "earning" && in.Type != "deduction" {
		e.Add("type", "pilih earning atau deduction")
	}
	if !e.OK() {
		return Component{}, &InputError{Fields: e}
	}
	if err := s.ensureDefaults(ctx, companyID); err != nil {
		return Component{}, err
	}
	isFixed, isTaxable := true, in.Type == "earning"
	if in.IsFixed != nil {
		isFixed = *in.IsFixed
	}
	if in.IsTaxable != nil {
		isTaxable = *in.IsTaxable
	}
	var c Component
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `INSERT INTO payroll_components (company_id, code, name, type, is_fixed, is_taxable, sort_order) VALUES ($1,$2,$3,$4,$5,$6,$7)
			RETURNING id, code, name, type, is_fixed, is_taxable, sort_order, is_active`,
			companyID, in.Code, in.Name, in.Type, isFixed, isTaxable, in.SortOrder).Scan(
			&c.ID, &c.Code, &c.Name, &c.Type, &c.IsFixed, &c.IsTaxable, &c.SortOrder, &c.IsActive)
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "payroll.component.create", "payroll_component", c.ID.String(), map[string]any{"code": c.Code})
	})
	if isUnique(err) {
		return Component{}, ErrConflict
	}
	return c, err
}

// ---- Gaji karyawan ----

func (s *Service) GetSalary(ctx context.Context, companyID, employeeID uuid.UUID) ([]SalaryItem, error) {
	if err := s.ensureDefaults(ctx, companyID); err != nil {
		return nil, err
	}
	out := []SalaryItem{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM employees WHERE company_id=$1 AND id=$2)`, companyID, employeeID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return employee.ErrNotFound
		}
		rows, err := tx.Query(ctx, `SELECT c.id, c.code, c.name, c.type, esc.amount
			FROM employee_salary_components esc JOIN payroll_components c ON c.id = esc.component_id
			WHERE esc.company_id=$1 AND esc.employee_id=$2 ORDER BY c.sort_order, c.code`, companyID, employeeID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var it SalaryItem
			if err := rows.Scan(&it.ComponentID, &it.Code, &it.Name, &it.Type, &it.Amount); err != nil {
				return err
			}
			out = append(out, it)
		}
		return rows.Err()
	})
	return out, err
}

// SetSalary mengganti komponen gaji karyawan; nominal komponen nonaktif dipertahankan.
func (s *Service) SetSalary(ctx context.Context, companyID, accountID, employeeID uuid.UUID, items []SalaryItemInput) ([]SalaryItem, error) {
	if err := s.ensureDefaults(ctx, companyID); err != nil {
		return nil, err
	}
	for _, it := range items {
		if it.ComponentID == uuid.Nil || it.Amount < 0 {
			return nil, inputErr(map[string]string{"items": "komponen dan nominal (>= 0) wajib valid"})
		}
	}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM employees WHERE company_id=$1 AND id=$2)`, companyID, employeeID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return employee.ErrNotFound
		}
		for _, it := range items {
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM payroll_components WHERE company_id=$1 AND id=$2 AND is_active)`, companyID, it.ComponentID).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return inputErr(map[string]string{"component_id": "komponen tidak ditemukan"})
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM employee_salary_components WHERE company_id=$1 AND employee_id=$2
			AND component_id IN (SELECT id FROM payroll_components WHERE company_id=$1 AND is_active)`, companyID, employeeID); err != nil {
			return err
		}
		for _, it := range items {
			if _, err := tx.Exec(ctx, `INSERT INTO employee_salary_components (company_id, employee_id, component_id, amount) VALUES ($1,$2,$3,$4)`,
				companyID, employeeID, it.ComponentID, it.Amount); err != nil {
				return err
			}
		}
		return activity.Log(ctx, tx, companyID, &accountID, "payroll.salary.set", "employee", employeeID.String(), map[string]any{"components": len(items)})
	})
	if err != nil {
		return nil, err
	}
	return s.GetSalary(ctx, companyID, employeeID)
}

// ---- Lembur ----

func (s *Service) ListOvertime(ctx context.Context, companyID uuid.UUID, status string) ([]Overtime, error) {
	out := []Overtime{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT o.id, o.employee_id, e.name, to_char(o.date,'YYYY-MM-DD'), o.hours::float8, o.reason, o.status, o.amount, o.created_at
			FROM overtime_requests o JOIN employees e ON e.id=o.employee_id
			WHERE o.company_id=$1 AND ($2='' OR o.status=$2) ORDER BY o.created_at DESC LIMIT 200`, companyID, status)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var o Overtime
			if err := rows.Scan(&o.ID, &o.EmployeeID, &o.EmployeeName, &o.Date, &o.Hours, &o.Reason, &o.Status, &o.Amount, &o.CreatedAt); err != nil {
				return err
			}
			out = append(out, o)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) CreateOvertime(ctx context.Context, companyID, accountID uuid.UUID, in OvertimeInput) (Overtime, error) {
	in.Reason = strings.TrimSpace(in.Reason)
	e := validate.Errors{}
	if in.EmployeeID == uuid.Nil {
		e.Add("employee_id", "wajib diisi")
	}
	if _, err := time.Parse("2006-01-02", in.Date); err != nil {
		e.Add("date", "format YYYY-MM-DD")
	}
	if in.Hours <= 0 || in.Hours > 24 {
		e.Add("hours", "harus lebih dari 0 dan maksimal 24")
	}
	validate.Required(e, "reason", in.Reason)
	validate.MaxLen(e, "reason", in.Reason, 300)
	if !e.OK() {
		return Overtime{}, &InputError{Fields: e}
	}
	var o Overtime
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var empName string
		err := tx.QueryRow(ctx, `SELECT name FROM employees WHERE company_id=$1 AND id=$2 AND status='active'`, companyID, in.EmployeeID).Scan(&empName)
		if errors.Is(err, pgx.ErrNoRows) {
			return employee.ErrNotFound
		}
		if err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `INSERT INTO overtime_requests (company_id, employee_id, date, hours, reason, requested_by) VALUES ($1,$2,$3::date,$4,$5,$6)
			RETURNING id, employee_id, to_char(date,'YYYY-MM-DD'), hours::float8, reason, status, amount, created_at`,
			companyID, in.EmployeeID, in.Date, in.Hours, in.Reason, accountID).Scan(&o.ID, &o.EmployeeID, &o.Date, &o.Hours, &o.Reason, &o.Status, &o.Amount, &o.CreatedAt)
		if err != nil {
			return err
		}
		o.EmployeeName = empName
		if err := approval.Start(ctx, tx, companyID, approval.TypeOvertime, o.ID, in.EmployeeID, fmt.Sprintf("Lembur %s %.1f jam: %s", in.Date, in.Hours, in.Reason)); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "payroll.overtime.create", "overtime_request", o.ID.String(), map[string]any{"employee_id": in.EmployeeID, "hours": in.Hours})
	})
	return o, err
}

// ReviewOvertime menyetujui/menolak lembur; saat disetujui, upah lembur dihitung dari gaji pokok (komponen GP / total tetap).
func (s *Service) ReviewOvertime(ctx context.Context, companyID, overtimeID uuid.UUID, a approval.Actor, approve bool) (Overtime, error) {
	accountID := a.AccountID
	status := "rejected"
	if approve {
		status = "approved"
	}
	var o Overtime
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var empID uuid.UUID
		var cur string
		var hours float64
		err := tx.QueryRow(ctx, `SELECT employee_id, status, hours::float8 FROM overtime_requests WHERE company_id=$1 AND id=$2 FOR UPDATE`, companyID, overtimeID).Scan(&empID, &cur, &hours)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if cur != "pending" {
			return ErrInvalidState
		}
		done, err := approval.Decide(ctx, tx, companyID, a, approval.TypeOvertime, overtimeID, approve, "")
		if err != nil {
			return err
		}
		if !done {
			o, err = scanOvertime(tx.QueryRow(ctx, `SELECT o.id, o.employee_id, e.name, to_char(o.date,'YYYY-MM-DD'), o.hours::float8, o.reason, o.status, o.amount, o.created_at
				FROM overtime_requests o JOIN employees e ON e.id=o.employee_id WHERE o.company_id=$1 AND o.id=$2`, companyID, overtimeID))
			return err
		}
		var amount int64
		if approve {
			wage, err := baseWage(ctx, tx, companyID, empID)
			if err != nil {
				return err
			}
			amount = OvertimePay(wage, hours)
		}
		if _, err := tx.Exec(ctx, `UPDATE overtime_requests SET status=$1, amount=$2, reviewed_by=$3, reviewed_at=now() WHERE company_id=$4 AND id=$5`,
			status, amount, accountID, companyID, overtimeID); err != nil {
			return err
		}
		o, err = scanOvertime(tx.QueryRow(ctx, `SELECT o.id, o.employee_id, e.name, to_char(o.date,'YYYY-MM-DD'), o.hours::float8, o.reason, o.status, o.amount, o.created_at
			FROM overtime_requests o JOIN employees e ON e.id=o.employee_id WHERE o.company_id=$1 AND o.id=$2`, companyID, overtimeID))
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "payroll.overtime."+status, "overtime_request", overtimeID.String(), map[string]any{"employee_id": empID, "amount": amount})
	})
	return o, err
}

func scanOvertime(row pgx.Row) (Overtime, error) {
	var o Overtime
	err := row.Scan(&o.ID, &o.EmployeeID, &o.EmployeeName, &o.Date, &o.Hours, &o.Reason, &o.Status, &o.Amount, &o.CreatedAt)
	return o, err
}

// ---- Kasbon ----

func (s *Service) ListAdvances(ctx context.Context, companyID uuid.UUID) ([]CashAdvance, error) {
	out := []CashAdvance{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT a.id, a.employee_id, e.name, a.amount, a.monthly_deduction, a.remaining, COALESCE(a.note,''), a.status, COALESCE(a.review_note,''), a.created_at
			FROM cash_advances a JOIN employees e ON e.id=a.employee_id WHERE a.company_id=$1 ORDER BY a.created_at DESC LIMIT 200`, companyID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var a CashAdvance
			if err := rows.Scan(&a.ID, &a.EmployeeID, &a.EmployeeName, &a.Amount, &a.MonthlyDeduction, &a.Remaining, &a.Note, &a.Status, &a.ReviewNote, &a.CreatedAt); err != nil {
				return err
			}
			out = append(out, a)
		}
		return rows.Err()
	})
	return out, err
}

// CreateAdvance mencatat kasbon oleh HR: langsung aktif (dipotong di payroll berikutnya).
func (s *Service) CreateAdvance(ctx context.Context, companyID, accountID uuid.UUID, in CashAdvanceInput) (CashAdvance, error) {
	return s.createAdvance(ctx, companyID, accountID, in, false)
}

// createAdvance: pending=true untuk pengajuan karyawan (ESS) — menunggu approval, belum dipotong.
func (s *Service) createAdvance(ctx context.Context, companyID, accountID uuid.UUID, in CashAdvanceInput, pending bool) (CashAdvance, error) {
	in.Note = strings.TrimSpace(in.Note)
	e := validate.Errors{}
	if in.EmployeeID == uuid.Nil {
		e.Add("employee_id", "wajib diisi")
	}
	if in.Amount <= 0 {
		e.Add("amount", "harus lebih dari 0")
	}
	if in.MonthlyDeduction <= 0 {
		e.Add("monthly_deduction", "harus lebih dari 0")
	} else if in.MonthlyDeduction > in.Amount {
		e.Add("monthly_deduction", "tidak boleh melebihi jumlah kasbon")
	}
	validate.MaxLen(e, "note", in.Note, 300)
	if !e.OK() {
		return CashAdvance{}, &InputError{Fields: e}
	}
	var a CashAdvance
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var empName string
		err := tx.QueryRow(ctx, `SELECT name FROM employees WHERE company_id=$1 AND id=$2 AND status='active'`, companyID, in.EmployeeID).Scan(&empName)
		if errors.Is(err, pgx.ErrNoRows) {
			return employee.ErrNotFound
		}
		if err != nil {
			return err
		}
		status := "active"
		if pending {
			status = "pending"
		}
		err = tx.QueryRow(ctx, `INSERT INTO cash_advances (company_id, employee_id, amount, monthly_deduction, remaining, note, created_by, status)
			VALUES ($1,$2,$3,$4,$3,NULLIF($5,''),$6,$7)
			RETURNING id, employee_id, amount, monthly_deduction, remaining, COALESCE(note,''), status, created_at`,
			companyID, in.EmployeeID, in.Amount, in.MonthlyDeduction, in.Note, accountID, status).Scan(
			&a.ID, &a.EmployeeID, &a.Amount, &a.MonthlyDeduction, &a.Remaining, &a.Note, &a.Status, &a.CreatedAt)
		if err != nil {
			return err
		}
		a.EmployeeName = empName
		if pending {
			if err := approval.Start(ctx, tx, companyID, approval.TypeCashAdvance, a.ID, in.EmployeeID,
				fmt.Sprintf("Kasbon %s, cicilan %s/bulan", money.Format(in.Amount), money.Format(in.MonthlyDeduction))); err != nil {
				return err
			}
		}
		return activity.Log(ctx, tx, companyID, &accountID, "payroll.advance.create", "cash_advance", a.ID.String(), map[string]any{"employee_id": in.EmployeeID, "amount": in.Amount})
	})
	return a, err
}

// ReviewAdvance memutus kasbon pending (ESS). Disetujui = aktif, dipotong mulai payroll berikutnya.
func (s *Service) ReviewAdvance(ctx context.Context, companyID, id uuid.UUID, a approval.Actor, approve bool, note string) (CashAdvance, error) {
	status := "rejected"
	if approve {
		status = "active"
	}
	var out CashAdvance
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var cur string
		var empID uuid.UUID
		err := tx.QueryRow(ctx, `SELECT status, employee_id FROM cash_advances WHERE company_id=$1 AND id=$2 FOR UPDATE`, companyID, id).Scan(&cur, &empID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if cur != "pending" {
			return ErrInvalidState
		}
		done, err := approval.Decide(ctx, tx, companyID, a, approval.TypeCashAdvance, id, approve, note)
		if err != nil {
			return err
		}
		if done {
			if _, err := tx.Exec(ctx, `UPDATE cash_advances SET status=$1, reviewed_by=$2, reviewed_at=now(), review_note=NULLIF($3,''), updated_at=now() WHERE company_id=$4 AND id=$5`,
				status, a.AccountID, strings.TrimSpace(note), companyID, id); err != nil {
				return err
			}
			if err := activity.Log(ctx, tx, companyID, &a.AccountID, "payroll.advance."+status, "cash_advance", id.String(), map[string]any{"employee_id": empID}); err != nil {
				return err
			}
		}
		return tx.QueryRow(ctx, `SELECT a.id, a.employee_id, e.name, a.amount, a.monthly_deduction, a.remaining, COALESCE(a.note,''), a.status, COALESCE(a.review_note,''), a.created_at
			FROM cash_advances a JOIN employees e ON e.id=a.employee_id WHERE a.company_id=$1 AND a.id=$2`, companyID, id).
			Scan(&out.ID, &out.EmployeeID, &out.EmployeeName, &out.Amount, &out.MonthlyDeduction, &out.Remaining, &out.Note, &out.Status, &out.ReviewNote, &out.CreatedAt)
	})
	return out, err
}

// ---- Payroll run ----

const runCols = `r.id, r.period, r.run_type, r.run_no, r.status, r.gross_total, r.deduction_total, r.pph_total, r.net_total,
	r.ias_status, r.ias_ref, r.ias_journal_id, r.ias_number, r.ias_error, r.ias_posted_at, r.calculated_at, r.finalized_at, r.created_at,
	r.cancelled_at, COALESCE(r.cancel_reason,''), r.corrects_run_id, r.reversal_ias_status, r.reversal_ias_ref, r.reversal_ias_error`

func scanRun(row pgx.Row) (Run, error) {
	var r Run
	err := row.Scan(&r.ID, &r.Period, &r.RunType, &r.RunNo, &r.Status, &r.GrossTotal, &r.DeductionTotal, &r.PPhTotal, &r.NetTotal,
		&r.IASStatus, &r.IASRef, &r.IASJournalID, &r.IASNumber, &r.IASEror, &r.IASPostedAt, &r.CalculatedAt, &r.FinalizedAt, &r.CreatedAt,
		&r.CancelledAt, &r.CancelReason, &r.CorrectsRunID, &r.ReversalIASStatus, &r.ReversalIASRef, &r.ReversalIASError)
	return r, err
}

func (s *Service) ListRuns(ctx context.Context, companyID uuid.UUID) ([]Run, error) {
	out := []Run{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+runCols+`, (SELECT count(*) FROM payroll_items i WHERE i.run_id=r.id) FROM payroll_runs r
			WHERE r.company_id=$1 ORDER BY r.period DESC, r.created_at DESC`, companyID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r Run
			if err := rows.Scan(&r.ID, &r.Period, &r.RunType, &r.RunNo, &r.Status, &r.GrossTotal, &r.DeductionTotal, &r.PPhTotal, &r.NetTotal,
				&r.IASStatus, &r.IASRef, &r.IASJournalID, &r.IASNumber, &r.IASEror, &r.IASPostedAt, &r.CalculatedAt, &r.FinalizedAt, &r.CreatedAt,
				&r.CancelledAt, &r.CancelReason, &r.CorrectsRunID, &r.ReversalIASStatus, &r.ReversalIASRef, &r.ReversalIASError, &r.ItemCount); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) GetRun(ctx context.Context, companyID, runID uuid.UUID) (RunDetail, error) {
	var d RunDetail
	d.Items = []Item{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		run, err := scanRun(tx.QueryRow(ctx, `SELECT `+runCols+` FROM payroll_runs r WHERE r.company_id=$1 AND r.id=$2`, companyID, runID))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		d.Run = run
		rows, err := tx.Query(ctx, `SELECT `+itemCols+` FROM payroll_items WHERE company_id=$1 AND run_id=$2 ORDER BY employee_name`, companyID, runID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			it, err := scanItem(rows)
			if err != nil {
				return err
			}
			d.Items = append(d.Items, it)
		}
		return rows.Err()
	})
	return d, err
}

const itemCols = `id, run_id, employee_id, employee_name, position_name, department_name, base_salary, earnings_total, deductions_total, pph21, net_pay, COALESCE(ptkp_status,''), COALESCE(ter_category,''), ter_rate::float8, breakdown, slip_no, tax_type, pph_dtp`

func scanItem(row pgx.Row) (Item, error) {
	var it Item
	var raw []byte
	err := row.Scan(&it.ID, &it.RunID, &it.EmployeeID, &it.EmployeeName, &it.PositionName, &it.DepartmentName, &it.BaseSalary, &it.EarningsTotal, &it.DeductionsTotal, &it.PPh21, &it.NetPay, &it.PTKPStatus, &it.TERCategory, &it.TERRate, &raw, &it.SlipNo, &it.TaxType, &it.PPhDTP)
	if err == nil {
		it.Breakdown = []BreakdownItem{}
		_ = json.Unmarshal(raw, &it.Breakdown)
	}
	return it, err
}

func (s *Service) CreateRun(ctx context.Context, companyID, accountID uuid.UUID, in RunInput) (Run, error) {
	in.Period = strings.TrimSpace(in.Period)
	if in.RunType == "" {
		in.RunType = "monthly"
	}
	e := validate.Errors{}
	if len(in.Period) != 7 || in.Period[4] != '-' {
		e.Add("period", "format YYYY-MM")
	} else if _, err := time.Parse("2006-01", in.Period); err != nil {
		e.Add("period", "format YYYY-MM")
	}
	if in.RunType != "monthly" && in.RunType != "thr" && in.RunType != "extra" {
		e.Add("run_type", "pilih monthly, thr, atau extra")
	}
	if !e.OK() {
		return Run{}, &InputError{Fields: e}
	}
	var run Run
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		// Nomor tertinggi, bukan jumlah run: draft bisa dihapus dan nomor slip memuat run_no.
		var n int
		if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(substring(run_no FROM '[0-9]+$')::int),0) FROM payroll_runs WHERE company_id=$1 AND period=$2`, companyID, in.Period).Scan(&n); err != nil {
			return err
		}
		prefix := "RUN"
		if in.RunType == "thr" {
			prefix = "THR"
		} else if in.RunType == "extra" {
			prefix = "EXT" // HR-PR-17: slip tambahan, boleh beberapa per periode
		}
		runNo := fmt.Sprintf("%s-%03d", prefix, n+1)
		var err error
		run, err = scanRun(tx.QueryRow(ctx, `INSERT INTO payroll_runs AS r (company_id, period, run_type, run_no, created_by, corrects_run_id) VALUES ($1,$2,$3,$4,$5,$6)
			RETURNING `+runCols, companyID, in.Period, in.RunType, runNo, accountID, in.correctsRunID))
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "payroll.run.create", "payroll_run", run.ID.String(), map[string]any{"period": in.Period, "type": in.RunType, "corrects_run_id": in.correctsRunID})
	})
	if isUnique(err) {
		return Run{}, ErrConflict
	}
	return run, err
}

func periodBounds(period string) (start, end time.Time) {
	st, _ := time.Parse("2006-01", period)
	start = time.Date(st.Year(), st.Month(), 1, 0, 0, 0, 0, time.UTC)
	end = start.AddDate(0, 1, -1)
	return start, end
}

func dateStr(t time.Time) string { return t.Format("2006-01-02") }

// countWorkdays menghitung hari kerja shift (workDays ISO; kosong = Senin–Jumat) antara start..end (inklusif) di luar hari libur.
func countWorkdays(start, end time.Time, workDays []int, holidays map[string]bool) int {
	n := 0
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		if !org.IsWorkday(workDays, d) {
			continue
		}
		if holidays[dateStr(d)] {
			continue
		}
		n++
	}
	return n
}

// Calculate menghitung ulang item payroll (hanya saat draft).
func (s *Service) Calculate(ctx context.Context, companyID, accountID, runID uuid.UUID) (RunDetail, error) {
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var period, runType, status string
		err := tx.QueryRow(ctx, `SELECT period, run_type, status FROM payroll_runs WHERE company_id=$1 AND id=$2 FOR UPDATE`, companyID, runID).Scan(&period, &runType, &status)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if status != "draft" {
			return ErrInvalidState
		}
		if _, err := tx.Exec(ctx, `DELETE FROM payroll_items WHERE company_id=$1 AND run_id=$2`, companyID, runID); err != nil {
			return err
		}
		// Ambil komponen default bila belum ada.
		var compCount int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM payroll_components WHERE company_id=$1`, companyID).Scan(&compCount); err != nil {
			return err
		}
		if compCount == 0 {
			return ErrInvalidState
		}
		start, end := periodBounds(period)
		holidays := map[string]bool{}
		hrows, err := tx.Query(ctx, `SELECT to_char(date,'YYYY-MM-DD') FROM holidays WHERE company_id=$1 AND date BETWEEN $2::date AND $3::date`, companyID, dateStr(start), dateStr(end))
		if err != nil {
			return err
		}
		for hrows.Next() {
			var d string
			if err := hrows.Scan(&d); err != nil {
				hrows.Close()
				return err
			}
			holidays[d] = true
		}
		hrows.Close()
		if err := hrows.Err(); err != nil {
			return err
		}

		// Karyawan aktif yang sudah bergabung sebelum akhir periode dan punya komponen gaji.
		type empRow struct {
			id         uuid.UUID
			name, ptkp string
			joinDate   time.Time
			kes, tk    bool
			birth      *time.Time
			family     int
			nonRes     bool
			pph26Rate  float64
			dtp        bool
		}
		bpjs := DefaultBPJSSettings
		if err := loadBPJSSettings(ctx, tx, companyID, &bpjs); err != nil {
			return err
		}
		// Denda keterlambatan (HR-ATT-07); tanpa baris pengaturan = 0.
		var finePerEvent, finePerMinute int64
		if err := tx.QueryRow(ctx, `SELECT late_fine_per_event, late_fine_per_minute FROM attendance_settings WHERE company_id=$1`, companyID).Scan(&finePerEvent, &finePerMinute); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		var emps []empRow
		// Kepesertaan BPJS ditandai dengan nomor kartu yang terisi di data karyawan.
		erows, err := tx.Query(ctx, `SELECT e.id, e.name, COALESCE(e.ptkp_status,''), e.join_date,
				COALESCE(btrim(e.bpjs_kesehatan),'') <> '', COALESCE(btrim(e.bpjs_ketenagakerjaan),'') <> '',
				e.birth_date, e.bpjs_family_extra, e.tax_residency='non_resident', e.pph26_rate::float8, e.pph21_dtp
			FROM employees e
			WHERE e.company_id=$1 AND (e.status='active' OR $3) AND e.join_date <= $2::date
			ORDER BY e.name`, companyID, dateStr(end), runType == "extra")
		if err != nil {
			return err
		}
		for erows.Next() {
			var er empRow
			if err := erows.Scan(&er.id, &er.name, &er.ptkp, &er.joinDate, &er.kes, &er.tk, &er.birth, &er.family, &er.nonRes, &er.pph26Rate, &er.dtp); err != nil {
				erows.Close()
				return err
			}
			emps = append(emps, er)
		}
		erows.Close()
		if err := erows.Err(); err != nil {
			return err
		}

		todayStr := clock.Now().In(clock.Jakarta()).Format("2006-01-02")
		today, _ := time.Parse("2006-01-02", todayStr)
		workdays := countWorkdays(start, end, nil, holidays)
		elapsedEnd := end
		if runType == "monthly" && today.Before(end) {
			elapsedEnd = today
		}
		if elapsedEnd.Before(start) {
			elapsedEnd = start.AddDate(0, 0, -1)
		}
		year := period[:4]

		var grossTotal, dedTotal, pphTotal, netTotal int64
		inserted := 0
		saveItem := func(empID uuid.UUID, empName, ptkp string, res MonthlyResult) error {
			// Nama jabatan & departemen untuk slip.
			var posName, deptName string
			_ = tx.QueryRow(ctx, `SELECT COALESCE((SELECT name FROM positions WHERE id=e.position_id),''), COALESCE((SELECT name FROM departments WHERE id=e.department_id),'')
			FROM employees e WHERE e.id=$1`, empID).Scan(&posName, &deptName)
			bd, _ := json.Marshal(res.Breakdown)
			taxType := res.TaxType
			if taxType == "" { // CalcExtra tidak mengisi jenis pajak
				taxType = "pph21"
			}
			if _, err := tx.Exec(ctx, `INSERT INTO payroll_items (company_id, run_id, employee_id, employee_name, position_name, department_name, base_salary, earnings_total, deductions_total, pph21, net_pay, ptkp_status, ter_category, ter_rate, breakdown, bpjs_company, bpjs_premium, pension_deduction, tax_type, pph_dtp, nontaxable_total)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21)`,
				companyID, runID, empID, empName, posName, deptName, res.BaseSalary, res.EarningsTotal, res.DeductionsTotal, res.PPh21, res.NetPay, ptkp, res.TERCategory, res.TERRate, bd,
				res.BPJSCompany, res.BPJSPremium, res.PensionDeduction, taxType, res.PPhDTP, res.NonTaxable); err != nil {
				return err
			}
			inserted++
			grossTotal += res.EarningsTotal
			dedTotal += res.DeductionsTotal
			pphTotal += res.PPh21 - res.PPhDTP // PPh yang benar-benar dipotong & disetor (DTP tidak)
			netTotal += res.NetPay
			return nil
		}
		// HR-PR-17: run extra hanya berisi baris yang diinput HR (karyawan nonaktif pun boleh, mis. sisa cuti saat keluar).
		extraLines := map[uuid.UUID][]ExtraLine{}
		if runType == "extra" {
			ls, err := loadExtraLines(ctx, tx, companyID, runID)
			if err != nil {
				return err
			}
			for _, l := range ls {
				extraLines[l.EmployeeID] = append(extraLines[l.EmployeeID], l)
			}
		}
		for _, em := range emps {
			var res MonthlyResult
			ptkp := NormalizePTKP(em.ptkp)
			if runType == "extra" {
				if len(extraLines[em.id]) == 0 {
					continue
				}
				if err := saveItem(em.id, em.name, ptkp, CalcExtra(extraLines[em.id], ptkp)); err != nil {
					return err
				}
				continue
			}
			// Komponen gaji karyawan.
			rows, err := tx.Query(ctx, `SELECT c.code, c.name, c.type, c.is_fixed, c.is_taxable, esc.amount
				FROM employee_salary_components esc JOIN payroll_components c ON c.id=esc.component_id
				WHERE esc.company_id=$1 AND esc.employee_id=$2 AND c.is_active ORDER BY c.sort_order, c.code`, companyID, em.id)
			if err != nil {
				return err
			}
			var earnings []CalcEarning
			var deductions []CalcDeduction
			var monthlyWage int64
			var hasAny bool
			for rows.Next() {
				var code, name, ctype string
				var fixed, isTaxable bool
				var amount int64
				if err := rows.Scan(&code, &name, &ctype, &fixed, &isTaxable, &amount); err != nil {
					rows.Close()
					return err
				}
				hasAny = true
				if ctype == "earning" {
					earnings = append(earnings, CalcEarning{Code: code, Name: name, Amount: amount, NonTaxable: !isTaxable})
					if fixed {
						monthlyWage += amount
					}
				} else if fixed {
					deductions = append(deductions, CalcDeduction{Code: code, Name: name, Amount: amount})
				}
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
			if !hasAny {
				continue
			}

			if runType == "thr" {
				res = calcTHR(monthlyWage, em.joinDate, end, ptkp, em.nonRes, em.pph26Rate, em.dtp)
				if res.EarningsTotal <= 0 {
					continue
				}
			} else {
				// Lembur disetujui pada periode ini.
				var overtime int64
				if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(amount),0) FROM overtime_requests WHERE company_id=$1 AND employee_id=$2 AND status='approved' AND date BETWEEN $3::date AND $4::date`,
					companyID, em.id, dateStr(start), dateStr(end)).Scan(&overtime); err != nil {
					return err
				}
				// Kehadiran & cuti untuk potongan alpa, memakai hari kerja shift karyawan.
				var workDays []int
				if err := tx.QueryRow(ctx, `SELECT sh.work_days FROM employees e LEFT JOIN shifts sh ON sh.id=e.shift_id WHERE e.company_id=$1 AND e.id=$2`, companyID, em.id).Scan(&workDays); err != nil {
					return err
				}
				present := 0
				if err := tx.QueryRow(ctx, `SELECT count(*) FROM attendance_records WHERE company_id=$1 AND employee_id=$2 AND date BETWEEN $3::date AND $4::date AND check_in_at IS NOT NULL`,
					companyID, em.id, dateStr(start), dateStr(elapsedEnd)).Scan(&present); err != nil {
					return err
				}
				leaveDays := 0
				lrows, err := tx.Query(ctx, `SELECT to_char(start_date,'YYYY-MM-DD'), to_char(end_date,'YYYY-MM-DD') FROM leave_requests
					WHERE company_id=$1 AND employee_id=$2 AND status='approved' AND start_date <= $4::date AND end_date >= $3::date
					  AND duration NOT IN ('late_arrival','early_leave') -- izin jam: tetap wajib hadir
					`,
					companyID, em.id, dateStr(start), dateStr(elapsedEnd))
				if err != nil {
					return err
				}
				for lrows.Next() {
					var sd, ed string
					if err := lrows.Scan(&sd, &ed); err != nil {
						lrows.Close()
						return err
					}
					ds, _ := time.Parse("2006-01-02", sd)
					de, _ := time.Parse("2006-01-02", ed)
					if ds.Before(start) {
						ds = start
					}
					if de.After(elapsedEnd) {
						de = elapsedEnd
					}
					if !de.Before(ds) {
						leaveDays += countWorkdays(ds, de, workDays, holidays)
					}
				}
				lrows.Close()
				if err := lrows.Err(); err != nil {
					return err
				}
				// Hari kerja efektif sejak bergabung.
				effStart := start
				if em.joinDate.After(effStart) {
					effStart = em.joinDate
				}
				empElapsedWorkdays := 0
				if !elapsedEnd.Before(effStart) {
					empElapsedWorkdays = countWorkdays(effStart, elapsedEnd, workDays, holidays)
				}
				alpa := empElapsedWorkdays - present - leaveDays
				if alpa < 0 {
					alpa = 0
				}
				if finePerEvent > 0 || finePerMinute > 0 {
					var lateCount, lateMinutes int64
					if err := tx.QueryRow(ctx, `SELECT count(*), COALESCE(SUM(late_minutes),0) FROM attendance_records
						WHERE company_id=$1 AND employee_id=$2 AND date BETWEEN $3::date AND $4::date AND late_minutes > 0`,
						companyID, em.id, dateStr(start), dateStr(end)).Scan(&lateCount, &lateMinutes); err != nil {
						return err
					}
					if fine := lateCount*finePerEvent + lateMinutes*finePerMinute; fine > 0 {
						deductions = append(deductions, CalcDeduction{Code: "TELAT", Name: "Denda keterlambatan", Kind: "late", Amount: fine,
							Note: fmt.Sprintf("%d kali, %d menit", lateCount, lateMinutes)})
					}
				}
				// Kasbon aktif: cicilan bulan ini.
				var kasbon []CalcDeduction
				arows, err := tx.Query(ctx, `SELECT id, COALESCE(note,''), monthly_deduction, remaining FROM cash_advances
					WHERE company_id=$1 AND employee_id=$2 AND status='active' AND remaining > 0 ORDER BY created_at`, companyID, em.id)
				if err != nil {
					return err
				}
				for arows.Next() {
					var aid uuid.UUID
					var note string
					var monthly, remaining int64
					if err := arows.Scan(&aid, &note, &monthly, &remaining); err != nil {
						arows.Close()
						return err
					}
					amt := monthly
					if amt > remaining {
						amt = remaining
					}
					kasbon = append(kasbon, CalcDeduction{Code: "KSB", Name: "Cicilan kasbon", Kind: "kasbon", Amount: amt, AdvanceID: aid.String(), Note: note})
				}
				arows.Close()
				if err := arows.Err(); err != nil {
					return err
				}
				// YTD untuk masa Desember: seluruh run final tahun ini sebelum bulan ini (bulanan + THR),
				// ditambah THR yang sudah final di bulan ini agar ikut direkonsiliasi.
				var ytdGross, ytdPPh, ytdPension int64
				if strings.HasSuffix(period, "-12") {
					if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(i.earnings_total - i.nontaxable_total + i.bpjs_premium),0), COALESCE(SUM(i.pph21),0), COALESCE(SUM(i.pension_deduction),0)
						FROM payroll_items i JOIN payroll_runs r ON r.id=i.run_id
						WHERE i.company_id=$1 AND i.employee_id=$2 AND r.status='finalized'
						  AND substr(r.period,1,4)=$3 AND (r.period < $4 OR (r.period = $4 AND r.run_type IN ('thr','extra')))`, companyID, em.id, year, period).Scan(&ytdGross, &ytdPPh, &ytdPension); err != nil {
						return err
					}
				}
				// Reimbursement approved yang belum dibayar dan tanggalnya di periode ini.
				var reimbs []CalcDeduction
				rrows, err := tx.Query(ctx, `SELECT id, category, amount, COALESCE(note,'') FROM reimbursements
					WHERE company_id=$1 AND employee_id=$2 AND status='approved' AND paid_run_id IS NULL
					  AND expense_date BETWEEN $3::date AND $4::date ORDER BY expense_date, created_at`,
					companyID, em.id, dateStr(start), dateStr(end))
				if err != nil {
					return err
				}
				for rrows.Next() {
					var rid uuid.UUID
					var cat, note string
					var amount int64
					if err := rrows.Scan(&rid, &cat, &amount, &note); err != nil {
						rrows.Close()
						return err
					}
					reimbs = append(reimbs, CalcDeduction{Code: "RMB", Name: "Reimbursement " + cat, Kind: "reimbursement", Amount: amount, Note: note, ReimbID: rid.String()})
				}
				rrows.Close()
				if err := rrows.Err(); err != nil {
					return err
				}
				// Insentif live tracking (HR-ATT-11): jarak tempuh & kunjungan klien pada periode ini.
				var perKm, perVisit int64
				if err := tx.QueryRow(ctx, `SELECT incentive_per_km, incentive_per_visit FROM tracking_settings WHERE company_id=$1`, companyID).Scan(&perKm, &perVisit); err != nil && !errors.Is(err, pgx.ErrNoRows) {
					return err
				}
				if perKm > 0 || perVisit > 0 {
					var distM float64
					var visits int
					if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(distance_m),0)::float8 FROM tracking_sessions
						WHERE company_id=$1 AND employee_id=$2 AND (start_at AT TIME ZONE 'Asia/Jakarta')::date BETWEEN $3::date AND $4::date`,
						companyID, em.id, dateStr(start), dateStr(end)).Scan(&distM); err != nil {
						return err
					}
					if err := tx.QueryRow(ctx, `SELECT count(*) FROM client_visits
						WHERE company_id=$1 AND employee_id=$2 AND (arrived_at AT TIME ZONE 'Asia/Jakarta')::date BETWEEN $3::date AND $4::date`,
						companyID, em.id, dateStr(start), dateStr(end)).Scan(&visits); err != nil {
						return err
					}
					km := distM / 1000
					incentive := int64(math.Round(km*float64(perKm))) + int64(visits)*perVisit
					if incentive > 0 {
						earnings = append(earnings, CalcEarning{Code: "INS", Name: "Insentif live tracking", Amount: incentive, Note: fmt.Sprintf("%.1f km, %d kunjungan", km, visits)})
					}
				}
				res = CalcMonthly(MonthlyInput{
					Period: period, BaseSalary: monthlyWage, Earnings: earnings, Overtime: overtime,
					Deductions: deductions, Kasbon: kasbon, Reimbursements: reimbs, AlpaDays: alpa, Workdays: empElapsedWorkdays,
					PTKP: ptkp, YTDGross: ytdGross, YTDPPh: ytdPPh, YTDPension: ytdPension,
					BPJSKes: em.kes, BPJSTK: em.tk, BPJS: bpjs, BPJSFamily: em.family, BirthDate: em.birth,
					NonResident: em.nonRes, PPh26Rate: em.pph26Rate, DTP: em.dtp,
				})
			}

			if err := saveItem(em.id, em.name, ptkp, res); err != nil {
				return err
			}
		}
		_ = workdays
		_ = inserted
		if _, err := tx.Exec(ctx, `UPDATE payroll_runs SET gross_total=$3, deduction_total=$4, pph_total=$5, net_total=$6, calculated_at=now(), updated_at=now() WHERE company_id=$1 AND id=$2`,
			companyID, runID, grossTotal, dedTotal, pphTotal, netTotal); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "payroll.run.calculate", "payroll_run", runID.String(), map[string]any{"items": inserted, "net_total": netTotal})
	})
	if err != nil {
		return RunDetail{}, err
	}
	return s.GetRun(ctx, companyID, runID)
}

// Finalize mengunci payroll: memberi nomor slip dan mengurangi sisa kasbon.
func (s *Service) Finalize(ctx context.Context, companyID, accountID, runID uuid.UUID) (RunDetail, error) {
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var period, runNo, status string
		err := tx.QueryRow(ctx, `SELECT period, run_no, status FROM payroll_runs WHERE company_id=$1 AND id=$2 FOR UPDATE`, companyID, runID).Scan(&period, &runNo, &status)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if status != "draft" {
			return ErrInvalidState
		}
		rows, err := tx.Query(ctx, `SELECT id, employee_id, breakdown FROM payroll_items WHERE company_id=$1 AND run_id=$2 ORDER BY employee_name`, companyID, runID)
		if err != nil {
			return err
		}
		type itemRow struct {
			id, empID uuid.UUID
			raw       []byte
		}
		var items []itemRow
		for rows.Next() {
			var it itemRow
			if err := rows.Scan(&it.id, &it.empID, &it.raw); err != nil {
				rows.Close()
				return err
			}
			items = append(items, it)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if len(items) == 0 {
			return ErrInvalidState
		}
		ym := strings.ReplaceAll(period, "-", "")
		for i, it := range items {
			slip := fmt.Sprintf("SLIP/%s/%s/%03d", ym, runNo, i+1)
			if _, err := tx.Exec(ctx, `UPDATE payroll_items SET slip_no=$3 WHERE company_id=$1 AND id=$2`, companyID, it.id, slip); err != nil {
				return err
			}
			var bd []BreakdownItem
			_ = json.Unmarshal(it.raw, &bd)
			for _, b := range bd {
				if b.Kind == "kasbon" && b.AdvanceID != nil && b.Amount > 0 {
					if _, err := tx.Exec(ctx, `UPDATE cash_advances SET remaining = GREATEST(0, remaining - $3),
						status = CASE WHEN remaining - $3 <= 0 THEN 'paid' ELSE 'active' END, updated_at=now()
						WHERE company_id=$1 AND id=$2 AND status='active'`, companyID, *b.AdvanceID, b.Amount); err != nil {
						return err
					}
				}
				if b.Kind == "reimbursement" && b.ReimbID != nil && b.Amount > 0 {
					if _, err := tx.Exec(ctx, `UPDATE reimbursements SET paid_run_id=$3, updated_at=now() WHERE company_id=$1 AND id=$2 AND paid_run_id IS NULL`, companyID, *b.ReimbID, runID); err != nil {
						return err
					}
				}
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE payroll_runs SET status='finalized', finalized_at=now(), finalized_by=$3, updated_at=now() WHERE company_id=$1 AND id=$2`, companyID, runID, accountID); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "payroll.run.finalize", "payroll_run", runID.String(), map[string]any{"items": len(items)})
	})
	if err != nil {
		return RunDetail{}, err
	}
	return s.GetRun(ctx, companyID, runID)
}

// ---- Mapping akun IAS ----

func (s *Service) GetMapping(ctx context.Context, companyID uuid.UUID) (map[string]string, error) {
	out := map[string]string{}
	for _, k := range MappingKeys {
		out[k] = ""
	}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT key, account_code FROM ias_account_mappings WHERE company_id=$1`, companyID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var k, v string
			if err := rows.Scan(&k, &v); err != nil {
				return err
			}
			out[k] = v
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) SetMapping(ctx context.Context, companyID, accountID uuid.UUID, in map[string]string) (map[string]string, error) {
	valid := map[string]bool{}
	for _, k := range MappingKeys {
		valid[k] = true
	}
	for k := range in {
		if !valid[k] {
			return nil, inputErr(map[string]string{k: "kunci mapping tidak dikenal"})
		}
	}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		for _, k := range MappingKeys {
			v := strings.TrimSpace(in[k])
			if v == "" {
				if _, err := tx.Exec(ctx, `DELETE FROM ias_account_mappings WHERE company_id=$1 AND key=$2`, companyID, k); err != nil {
					return err
				}
				continue
			}
			if _, err := tx.Exec(ctx, `INSERT INTO ias_account_mappings (company_id, key, account_code) VALUES ($1,$2,$3)
				ON CONFLICT (company_id, key) DO UPDATE SET account_code=EXCLUDED.account_code, updated_at=now()`, companyID, k, v); err != nil {
				return err
			}
		}
		return activity.Log(ctx, tx, companyID, &accountID, "payroll.ias_mapping.set", "ias_account_mapping", companyID.String(), map[string]any{"keys": len(in)})
	})
	if err != nil {
		return nil, err
	}
	return s.GetMapping(ctx, companyID)
}

// ---- Jurnal IAS ----

func buildJournalLines(run Run, items []Item, mapping map[string]string) ([]ias.JournalLine, int64, error) {
	var kasbon, otherDed, bpjsEmp, bpjsCo int64
	for _, it := range items {
		for _, b := range it.Breakdown {
			switch b.Kind {
			case "kasbon":
				kasbon += b.Amount
			case "alpa", "deduction", "late":
				otherDed += b.Amount
			case "bpjs":
				bpjsEmp += b.Amount
			case "bpjs_company":
				bpjsCo += b.Amount
			}
		}
	}
	need := []struct {
		key    string
		amount int64
		debit  bool
		memo   string
	}{
		{"expense_salary", run.GrossTotal, true, "Beban gaji " + run.Period + " " + run.RunNo},
		{"expense_bpjs", bpjsCo, true, "Beban iuran BPJS perusahaan " + run.Period},
		{"payable_tax", run.PPhTotal, false, "Utang PPh 21 " + run.Period},
		{"payable_bpjs", bpjsEmp + bpjsCo, false, "Utang iuran BPJS " + run.Period},
		{"payable_other", otherDed, false, "Utang potongan lain " + run.Period},
		{"receivable_loan", kasbon, false, "Piutang kasbon karyawan " + run.Period},
		{"payable_net", run.NetTotal, false, "Gaji bersih dibayar " + run.Period},
	}
	lines := []ias.JournalLine{}
	var debit, credit int64
	for _, n := range need {
		if n.amount <= 0 {
			continue
		}
		code := strings.TrimSpace(mapping[n.key])
		if code == "" {
			return nil, 0, fmt.Errorf("%w: %s", ErrMapping, n.key)
		}
		cents := n.amount * 100
		line := ias.JournalLine{AccountCode: code, Memo: n.memo}
		if n.debit {
			line.Debit = cents
			debit += cents
		} else {
			line.Credit = cents
			credit += cents
		}
		lines = append(lines, line)
	}
	if credit > debit {
		// Data lama dengan take home pay terpotong nol: kelebihan potongan menjadi piutang karyawan (debit).
		shortfall := credit - debit
		code := strings.TrimSpace(mapping["receivable_loan"])
		if code == "" {
			return nil, 0, fmt.Errorf("%w: receivable_loan", ErrMapping)
		}
		lines = append(lines, ias.JournalLine{AccountCode: code, Debit: shortfall, Memo: "Kelebihan potongan menjadi piutang karyawan " + run.Period})
		debit += shortfall
	}
	if debit != credit {
		return nil, 0, fmt.Errorf("jurnal tidak seimbang: debit %d kredit %d", debit, credit)
	}
	return lines, debit, nil
}

func (s *Service) journalRef(run Run) string {
	return "PAYROLL/" + run.Period + "/" + run.RunNo
}

// PostToIAS mengirim jurnal payroll final ke IAS sebagai draf dan menyimpan statusnya.
func (s *Service) PostToIAS(ctx context.Context, companyID, accountID, runID uuid.UUID) (Run, error) {
	iasClient, err := s.iasFor(ctx, companyID)
	if err != nil {
		return Run{}, err
	}
	if !iasClient.Configured() {
		return Run{}, ErrNotConfigured
	}
	var run Run
	var lines []ias.JournalLine
	var postingErr error
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var err error
		run, err = scanRun(tx.QueryRow(ctx, `SELECT `+runCols+` FROM payroll_runs r WHERE r.company_id=$1 AND r.id=$2 FOR UPDATE`, companyID, runID))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if run.Status != "finalized" {
			return ErrInvalidState
		}
		if run.IASStatus == "posted" || run.IASStatus == "reversed" {
			return ErrInvalidState
		}
		mapping := map[string]string{}
		mrows, err := tx.Query(ctx, `SELECT key, account_code FROM ias_account_mappings WHERE company_id=$1`, companyID)
		if err != nil {
			return err
		}
		for mrows.Next() {
			var k, v string
			if err := mrows.Scan(&k, &v); err != nil {
				mrows.Close()
				return err
			}
			mapping[k] = v
		}
		mrows.Close()
		rows, err := tx.Query(ctx, `SELECT `+itemCols+` FROM payroll_items WHERE company_id=$1 AND run_id=$2`, companyID, runID)
		if err != nil {
			return err
		}
		var items []Item
		for rows.Next() {
			it, err := scanItem(rows)
			if err != nil {
				rows.Close()
				return err
			}
			items = append(items, it)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		lines, _, err = buildJournalLines(run, items, mapping)
		if errors.Is(err, ErrMapping) {
			return err
		}
		if err != nil {
			return err
		}
		ref := s.journalRef(run)
		_, end := periodBounds(run.Period)
		in := ias.JournalInput{Source: "eraya_hr", Ref: ref, Date: dateStr(end), Memo: "Payroll " + run.Period + " " + run.RunNo, Lines: lines}
		j, err := iasClient.PostJournal(ctx, in)
		if err != nil {
			postingErr = err
			_, _ = tx.Exec(ctx, `UPDATE payroll_runs SET ias_status='failed', ias_ref=$3, ias_error=$4, updated_at=now() WHERE company_id=$1 AND id=$2`, companyID, runID, ref, err.Error())
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE payroll_runs SET ias_status=$3, ias_ref=$4, ias_journal_id=$5, ias_number=$6, ias_error=NULL, ias_posted_at=now(), updated_at=now()
			WHERE company_id=$1 AND id=$2`, companyID, runID, j.Status, ref, j.ID, j.Number); err != nil {
			return err
		}
		if err := activity.Log(ctx, tx, companyID, &accountID, "payroll.run.post_to_ias", "payroll_run", runID.String(), map[string]any{"ref": ref, "journal_id": j.ID, "status": j.Status}); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return Run{}, err
	}
	if postingErr != nil {
		// Perbarui kolom gagal tetap tersimpan karena transaksi sudah commit di atas.
		return Run{}, postingErr
	}
	return scanRunRow(ctx, s.pool, companyID, runID)
}

func scanRunRow(ctx context.Context, pool *pgxpool.Pool, companyID, runID uuid.UUID) (Run, error) {
	var run Run
	err := db.WithCompany(ctx, pool, companyID, func(tx pgx.Tx) error {
		var err error
		run, err = scanRun(tx.QueryRow(ctx, `SELECT `+runCols+` FROM payroll_runs r WHERE r.company_id=$1 AND r.id=$2`, companyID, runID))
		return err
	})
	return run, err
}

// RefreshIASStatus memeriksa status jurnal di IAS (polling) dan menyimpannya.
func (s *Service) RefreshIASStatus(ctx context.Context, companyID, runID uuid.UUID) (Run, error) {
	iasClient, err := s.iasFor(ctx, companyID)
	if err != nil {
		return Run{}, err
	}
	if !iasClient.Configured() {
		return Run{}, ErrNotConfigured
	}
	run, err := scanRunRow(ctx, s.pool, companyID, runID)
	if err != nil {
		return Run{}, err
	}
	if run.IASRef == nil || *run.IASRef == "" {
		return Run{}, ErrInvalidState
	}
	j, err := iasClient.GetJournal(ctx, "eraya_hr", *run.IASRef)
	if err != nil {
		return Run{}, err
	}
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE payroll_runs SET ias_status=$3, ias_journal_id=COALESCE($4, ias_journal_id), ias_number=COALESCE($5, ias_number), ias_error=NULL, updated_at=now()
			WHERE company_id=$1 AND id=$2`, companyID, runID, j.Status, j.ID, j.Number)
		return err
	})
	if err != nil {
		return Run{}, err
	}
	return scanRunRow(ctx, s.pool, companyID, runID)
}

// ---- Slip gaji (ESS) ----

func (s *Service) ListMyPayslips(ctx context.Context, companyID, accountID uuid.UUID) ([]Item, error) {
	ref, err := s.emp.ResolveForAccount(ctx, companyID, accountID)
	if err != nil {
		return nil, err
	}
	out := []Item{}
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT i.id, i.run_id, i.employee_id, i.employee_name, i.position_name, i.department_name, i.base_salary, i.earnings_total, i.deductions_total, i.pph21, i.net_pay,
			COALESCE(i.ptkp_status,''), COALESCE(i.ter_category,''), i.ter_rate::float8, i.breakdown, i.slip_no, r.period, r.run_type, i.tax_type, i.pph_dtp
			FROM payroll_items i JOIN payroll_runs r ON r.id=i.run_id
			WHERE i.company_id=$1 AND i.employee_id=$2 AND r.status='finalized' ORDER BY r.period DESC, i.created_at DESC`, companyID, ref.ID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			it, err := scanPayslip(rows)
			if err != nil {
				return err
			}
			out = append(out, it)
		}
		return rows.Err()
	})
	return out, err
}

// GetPayslip mengambil satu slip; bila bukan pemilik, wajib punya izin payroll:view (diatur handler).
func (s *Service) GetPayslip(ctx context.Context, companyID, itemID uuid.UUID) (Item, error) {
	var it Item
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var err error
		it, err = scanPayslip(tx.QueryRow(ctx, `SELECT i.id, i.run_id, i.employee_id, i.employee_name, i.position_name, i.department_name, i.base_salary, i.earnings_total, i.deductions_total, i.pph21, i.net_pay,
			COALESCE(i.ptkp_status,''), COALESCE(i.ter_category,''), i.ter_rate::float8, i.breakdown, i.slip_no, r.period, r.run_type, i.tax_type, i.pph_dtp
			FROM payroll_items i JOIN payroll_runs r ON r.id=i.run_id
			WHERE i.company_id=$1 AND i.id=$2 AND r.status='finalized'`, companyID, itemID))
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Item{}, ErrNotFound
	}
	return it, err
}

func scanPayslip(row pgx.Row) (Item, error) {
	var it Item
	var raw []byte
	err := row.Scan(&it.ID, &it.RunID, &it.EmployeeID, &it.EmployeeName, &it.PositionName, &it.DepartmentName, &it.BaseSalary, &it.EarningsTotal, &it.DeductionsTotal, &it.PPh21, &it.NetPay,
		&it.PTKPStatus, &it.TERCategory, &it.TERRate, &raw, &it.SlipNo, &it.Period, &it.RunType, &it.TaxType, &it.PPhDTP)
	if err == nil {
		it.Breakdown = []BreakdownItem{}
		_ = json.Unmarshal(raw, &it.Breakdown)
	}
	return it, err
}

func (s *Service) MyPayslip(ctx context.Context, companyID, accountID, itemID uuid.UUID) (Item, error) {
	ref, err := s.emp.ResolveForAccount(ctx, companyID, accountID)
	if err != nil {
		return Item{}, err
	}
	it, err := s.GetPayslip(ctx, companyID, itemID)
	if err != nil {
		return Item{}, err
	}
	if it.EmployeeID != ref.ID {
		return Item{}, ErrNotFound
	}
	return it, nil
}

var _ = math.Round
