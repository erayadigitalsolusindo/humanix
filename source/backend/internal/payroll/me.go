package payroll

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/approval"
	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/httpx"
)

// ---- ESS mobile "/me": karyawan selalu diambil dari akun yang login ----

// baseWage = gaji pokok (komponen GP), atau total pendapatan tetap bila GP tidak ada.
func baseWage(ctx context.Context, tx pgx.Tx, companyID, empID uuid.UUID) (int64, error) {
	var wage int64
	err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(esc.amount) FILTER (WHERE c.code='GP'), SUM(esc.amount) FILTER (WHERE c.type='earning' AND c.is_fixed), 0)
		FROM employee_salary_components esc JOIN payroll_components c ON c.id=esc.component_id
		WHERE esc.company_id=$1 AND esc.employee_id=$2`, companyID, empID).Scan(&wage)
	return wage, err
}

func (s *Service) myEmployee(ctx context.Context, companyID, accountID uuid.UUID) (uuid.UUID, error) {
	ref, err := s.emp.ResolveForAccount(ctx, companyID, accountID)
	return ref.ID, err
}

func (s *Service) ListMyOvertime(ctx context.Context, companyID, accountID uuid.UUID) ([]Overtime, error) {
	empID, err := s.myEmployee(ctx, companyID, accountID)
	if err != nil {
		return nil, err
	}
	out := []Overtime{}
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT o.id, o.employee_id, e.name, to_char(o.date,'YYYY-MM-DD'), o.hours::float8, o.reason, o.status, o.amount, o.created_at
			FROM overtime_requests o JOIN employees e ON e.id=o.employee_id
			WHERE o.company_id=$1 AND o.employee_id=$2 ORDER BY o.created_at DESC LIMIT 100`, companyID, empID)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Overtime, error) { return scanOvertime(r) })
		return err
	})
	return out, err
}

func (s *Service) CreateMyOvertime(ctx context.Context, companyID, accountID uuid.UUID, in OvertimeInput) (Overtime, error) {
	empID, err := s.myEmployee(ctx, companyID, accountID)
	if err != nil {
		return Overtime{}, err
	}
	in.EmployeeID = empID
	return s.CreateOvertime(ctx, companyID, accountID, in)
}

// OvertimeEstimate: perkiraan upah lembur karyawan sendiri (rumus sama dengan saat disetujui).
type OvertimeEstimate struct {
	Hours      float64 `json:"hours"`
	HourlyRate int64   `json:"hourly_rate"`
	Amount     int64   `json:"amount"`
	WageSet    bool    `json:"wage_set"`
}

func (s *Service) MyOvertimeEstimate(ctx context.Context, companyID, accountID uuid.UUID, hours float64) (OvertimeEstimate, error) {
	if hours <= 0 || hours > 24 {
		return OvertimeEstimate{}, inputErr(map[string]string{"hours": "harus lebih dari 0 dan maksimal 24"})
	}
	empID, err := s.myEmployee(ctx, companyID, accountID)
	if err != nil {
		return OvertimeEstimate{}, err
	}
	var wage int64
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		wage, err = baseWage(ctx, tx, companyID, empID)
		return err
	})
	if err != nil {
		return OvertimeEstimate{}, err
	}
	return OvertimeEstimate{Hours: hours, HourlyRate: int64(math.Round(float64(wage) / 173.0)), Amount: OvertimePay(wage, hours), WageSet: wage > 0}, nil
}

func (s *Service) ListMyAdvances(ctx context.Context, companyID, accountID uuid.UUID) ([]CashAdvance, error) {
	empID, err := s.myEmployee(ctx, companyID, accountID)
	if err != nil {
		return nil, err
	}
	out := []CashAdvance{}
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT a.id, a.employee_id, e.name, a.amount, a.monthly_deduction, a.remaining, COALESCE(a.note,''), a.status, COALESCE(a.review_note,''), a.created_at
			FROM cash_advances a JOIN employees e ON e.id=a.employee_id WHERE a.company_id=$1 AND a.employee_id=$2 ORDER BY a.created_at DESC LIMIT 100`, companyID, empID)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (CashAdvance, error) {
			var a CashAdvance
			return a, r.Scan(&a.ID, &a.EmployeeID, &a.EmployeeName, &a.Amount, &a.MonthlyDeduction, &a.Remaining, &a.Note, &a.Status, &a.ReviewNote, &a.CreatedAt)
		})
		return err
	})
	return out, err
}

func (s *Service) CreateMyAdvance(ctx context.Context, companyID, accountID uuid.UUID, in CashAdvanceInput) (CashAdvance, error) {
	empID, err := s.myEmployee(ctx, companyID, accountID)
	if err != nil {
		return CashAdvance{}, err
	}
	in.EmployeeID = empID
	return s.createAdvance(ctx, companyID, accountID, in, true)
}

func (s *Service) CancelMyAdvance(ctx context.Context, companyID, accountID, id uuid.UUID) (any, error) {
	if err := s.cancelOwn(ctx, companyID, accountID, id, "cash_advances", approval.TypeCashAdvance, ErrInvalidState); err != nil {
		return nil, err
	}
	return map[string]string{"id": id.String(), "status": "cancelled"}, nil
}

// AdvanceEstimate: cicilan kasbon gabungan (aktif + baru) dibanding gaji pokok sendiri.
type AdvanceEstimate struct {
	ActiveMonthly int64   `json:"active_monthly"`
	TotalMonthly  int64   `json:"total_monthly"`
	Percent       float64 `json:"percent"`
	WageSet       bool    `json:"wage_set"`
}

// advancePercent dibulatkan 1 desimal; 0 bila gaji pokok belum diatur.
func advancePercent(total, wage int64) float64 {
	if wage <= 0 {
		return 0
	}
	return math.Round(float64(total)*1000/float64(wage)) / 10
}

func (s *Service) MyAdvanceEstimate(ctx context.Context, companyID, accountID uuid.UUID, monthly int64) (AdvanceEstimate, error) {
	if monthly < 0 {
		return AdvanceEstimate{}, inputErr(map[string]string{"monthly_deduction": "tidak boleh negatif"})
	}
	empID, err := s.myEmployee(ctx, companyID, accountID)
	if err != nil {
		return AdvanceEstimate{}, err
	}
	var wage, active int64
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if wage, err = baseWage(ctx, tx, companyID, empID); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT COALESCE(SUM(LEAST(monthly_deduction, remaining)),0) FROM cash_advances WHERE company_id=$1 AND employee_id=$2 AND status='active'`,
			companyID, empID).Scan(&active)
	})
	if err != nil {
		return AdvanceEstimate{}, err
	}
	total := active + monthly
	return AdvanceEstimate{ActiveMonthly: active, TotalMonthly: total, Percent: advancePercent(total, wage), WageSet: wage > 0}, nil
}

// cancelOwn membatalkan pengajuan pending milik karyawan sendiri; tahap approval pending ikut cancelled.
func (s *Service) cancelOwn(ctx context.Context, companyID, accountID, id uuid.UUID, table, reqType string, notPending error) error {
	empID, err := s.myEmployee(ctx, companyID, accountID)
	if err != nil {
		return err
	}
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var cur string
		// table hanya dari konstanta pemanggil, bukan input.
		err := tx.QueryRow(ctx, `SELECT status FROM `+table+` WHERE company_id=$1 AND id=$2 AND employee_id=$3 FOR UPDATE`, companyID, id, empID).Scan(&cur)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if cur != "pending" {
			return notPending
		}
		if _, err := tx.Exec(ctx, `UPDATE `+table+` SET status='cancelled' WHERE company_id=$1 AND id=$2`, companyID, id); err != nil {
			return err
		}
		if err := approval.Cancel(ctx, tx, companyID, reqType, id); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, reqType+".cancel", reqType, id.String(), map[string]any{"employee_id": empID})
	})
}

func (s *Service) CancelMyOvertime(ctx context.Context, companyID, accountID, id uuid.UUID) (any, error) {
	if err := s.cancelOwn(ctx, companyID, accountID, id, "overtime_requests", approval.TypeOvertime, ErrInvalidState); err != nil {
		return nil, err
	}
	var o Overtime
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) (err error) {
		o, err = scanOvertime(tx.QueryRow(ctx, `SELECT o.id, o.employee_id, e.name, to_char(o.date,'YYYY-MM-DD'), o.hours::float8, o.reason, o.status, o.amount, o.created_at
			FROM overtime_requests o JOIN employees e ON e.id=o.employee_id WHERE o.company_id=$1 AND o.id=$2`, companyID, id))
		return err
	})
	return o, err
}

func (s *Service) CancelMyReimbursement(ctx context.Context, companyID, accountID, id uuid.UUID) (any, error) {
	if err := s.cancelOwn(ctx, companyID, accountID, id, "reimbursements", approval.TypeReimbursement, ErrReimbNotPend); err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, ErrReimbNotFound
		}
		return nil, err
	}
	return s.GetReimbursement(ctx, companyID, id)
}

// MyA1 adalah bukti potong 1721-A1 bernomor milik karyawan sendiri.
type MyA1 struct {
	TaxYear int    `json:"tax_year"`
	Number  string `json:"number"`
}

func (s *Service) ListMyA1(ctx context.Context, companyID, accountID uuid.UUID) ([]MyA1, error) {
	empID, err := s.myEmployee(ctx, companyID, accountID)
	if err != nil {
		return nil, err
	}
	out := []MyA1{}
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT tax_year, number FROM payroll_a1_slips WHERE company_id=$1 AND employee_id=$2 ORDER BY tax_year DESC`, companyID, empID)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (MyA1, error) {
			var a MyA1
			return a, r.Scan(&a.TaxYear, &a.Number)
		})
		return err
	})
	return out, err
}

func (s *Service) MyA1PDF(ctx context.Context, companyID, accountID uuid.UUID, year string) ([]byte, string, error) {
	empID, err := s.myEmployee(ctx, companyID, accountID)
	if err != nil {
		return nil, "", err
	}
	return s.A1PDF(ctx, companyID, year, empID)
}

// ---- HTTP ----

func (h *Handler) myOvertime(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.ListMyOvertime(r.Context(), p.CompanyID, p.AccountID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createMyOvertime(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in OvertimeInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.CreateMyOvertime(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, item)
}

func (h *Handler) myOvertimeEstimate(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	hours, err := strconv.ParseFloat(strings.TrimSpace(r.URL.Query().Get("hours")), 64)
	if err != nil {
		writeErr(w, inputErr(map[string]string{"hours": "angka wajib diisi"}))
		return
	}
	est, err := h.svc.MyOvertimeEstimate(r.Context(), p.CompanyID, p.AccountID, hours)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, est)
}

func (h *Handler) myAdvances(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.ListMyAdvances(r.Context(), p.CompanyID, p.AccountID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createMyAdvance(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in CashAdvanceInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.CreateMyAdvance(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, item)
}

func (h *Handler) myAdvanceEstimate(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	monthly, err := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("monthly_deduction")), 10, 64)
	if err != nil {
		writeErr(w, inputErr(map[string]string{"monthly_deduction": "angka wajib diisi"}))
		return
	}
	est, err := h.svc.MyAdvanceEstimate(r.Context(), p.CompanyID, p.AccountID, monthly)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, est)
}

func (h *Handler) cancelMy(fn func(ctx context.Context, companyID, accountID, id uuid.UUID) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := auth.From(r.Context())
		id, ok := idParam(r)
		if !ok {
			httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id tidak valid.", nil)
			return
		}
		item, err := fn(r.Context(), p.CompanyID, p.AccountID, id)
		if err != nil {
			writeErr(w, err)
			return
		}
		httpx.JSON(w, http.StatusOK, item)
	}
}

func (h *Handler) myA1(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.ListMyA1(r.Context(), p.CompanyID, p.AccountID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) myA1PDF(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	year, err := parseReportYear(chi.URLParam(r, "year"))
	if err != nil {
		writeErr(w, err)
		return
	}
	data, name, err := h.svc.MyA1PDF(r.Context(), p.CompanyID, p.AccountID, year)
	if err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
