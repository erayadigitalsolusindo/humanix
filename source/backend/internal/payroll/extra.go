package payroll

// HR-PR-17 slip gaji tambahan di luar periode (run_type 'extra') dan HR-PR-21 tunjangan sisa cuti.

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/httpx"
)

type ExtraLine struct {
	ID           uuid.UUID `json:"id"`
	EmployeeID   uuid.UUID `json:"employee_id"`
	EmployeeName string    `json:"employee_name"`
	Code         string    `json:"code"`
	Name         string    `json:"name"`
	Amount       int64     `json:"amount"`
	Note         string    `json:"note"`
}

type ExtraLineInput struct {
	EmployeeID uuid.UUID `json:"employee_id"`
	Code       string    `json:"code"`
	Name       string    `json:"name"`
	Amount     int64     `json:"amount"`
	Note       string    `json:"note"`
}

// LeaveEncashmentInput: tunjangan sisa cuti = sisa hari × upah tetap sebulan / divisor.
type LeaveEncashmentInput struct {
	Year        int         `json:"year"`
	LeaveTypeID *uuid.UUID  `json:"leave_type_id"` // kosong = jenis berkode CT (Cuti Tahunan)
	Divisor     int         `json:"divisor"`       // default 30 (upah sehari = 1/30 upah sebulan)
	EmployeeIDs []uuid.UUID `json:"employee_ids"`  // kosong = semua karyawan yang punya sisa cuti
}

// CalcExtra: slip tambahan; PPh 21 TER atas jumlah bruto slip ini (sama seperti THR), direkonsiliasi di masa Desember.
func CalcExtra(lines []ExtraLine, ptkp string) MonthlyResult {
	res := MonthlyResult{Breakdown: []BreakdownItem{}}
	res.TERCategory = TERCategory(NormalizePTKP(ptkp))
	for _, l := range lines {
		res.EarningsTotal += l.Amount
		res.Breakdown = append(res.Breakdown, BreakdownItem{Code: l.Code, Name: l.Name, Kind: "earning", Amount: l.Amount, Note: l.Note})
	}
	if res.EarningsTotal <= 0 {
		return res
	}
	tax, rateBP := PPh21TER(res.TERCategory, res.EarningsTotal)
	res.PPh21 = tax
	res.TERRate = float64(rateBP) / 100
	res.NetPay = max(res.EarningsTotal-res.PPh21, 0)
	return res
}

// encashAmount: pembulatan rupiah terdekat.
func encashAmount(days float64, monthlyWage int64, divisor int) int64 {
	if days <= 0 || monthlyWage <= 0 || divisor <= 0 {
		return 0
	}
	return int64(math.Round(days * float64(monthlyWage) / float64(divisor)))
}

// loadExtraLines: baris run extra, urut nama karyawan.
func loadExtraLines(ctx context.Context, tx pgx.Tx, companyID, runID uuid.UUID) ([]ExtraLine, error) {
	rows, err := tx.Query(ctx, `SELECT l.id, l.employee_id, e.name, l.code, l.name, l.amount, l.note FROM payroll_extra_lines l JOIN employees e ON e.id=l.employee_id
		WHERE l.company_id=$1 AND l.run_id=$2 ORDER BY e.name, l.created_at`, companyID, runID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (ExtraLine, error) {
		var l ExtraLine
		err := r.Scan(&l.ID, &l.EmployeeID, &l.EmployeeName, &l.Code, &l.Name, &l.Amount, &l.Note)
		return l, err
	})
}

// extraDraft memastikan run ada, berjenis extra, dan masih draft.
func extraDraft(ctx context.Context, tx pgx.Tx, companyID, runID uuid.UUID) error {
	var runType, status string
	err := tx.QueryRow(ctx, `SELECT run_type, status FROM payroll_runs WHERE company_id=$1 AND id=$2 FOR UPDATE`, companyID, runID).Scan(&runType, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if runType != "extra" || status != "draft" {
		return ErrInvalidState
	}
	return nil
}

func (s *Service) ListExtraLines(ctx context.Context, companyID, runID uuid.UUID) ([]ExtraLine, error) {
	out := []ExtraLine{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		ls, err := loadExtraLines(ctx, tx, companyID, runID)
		if ls != nil {
			out = ls
		}
		return err
	})
	return out, err
}

func validateLines(in []ExtraLineInput) error {
	fields := map[string]string{}
	if len(in) > 5000 {
		fields["items"] = "maksimal 5.000 baris"
	}
	for i := range in {
		l := &in[i]
		l.Code, l.Name, l.Note = strings.ToUpper(strings.TrimSpace(l.Code)), strings.TrimSpace(l.Name), strings.TrimSpace(l.Note)
		key := fmt.Sprintf("items[%d]", i)
		switch {
		case l.EmployeeID == uuid.Nil:
			fields[key] = "employee_id wajib"
		case l.Code == "" || len(l.Code) > 20:
			fields[key] = "kode wajib, maks 20 karakter"
		case l.Name == "" || len(l.Name) > 120:
			fields[key] = "nama wajib, maks 120 karakter"
		case l.Amount <= 0:
			fields[key] = "jumlah harus > 0"
		}
	}
	if len(fields) > 0 {
		return &InputError{Fields: fields}
	}
	return nil
}

// SetExtraLines mengganti seluruh baris run extra (draft). Karyawan dicek milik perusahaan ini.
func (s *Service) SetExtraLines(ctx context.Context, companyID, accountID, runID uuid.UUID, in []ExtraLineInput) ([]ExtraLine, error) {
	if err := validateLines(in); err != nil {
		return nil, err
	}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if err := extraDraft(ctx, tx, companyID, runID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM payroll_extra_lines WHERE company_id=$1 AND run_id=$2`, companyID, runID); err != nil {
			return err
		}
		var total int64
		for _, l := range in {
			tag, err := tx.Exec(ctx, `INSERT INTO payroll_extra_lines (company_id, run_id, employee_id, code, name, amount, note)
				SELECT $1,$2,id,$4,$5,$6,$7 FROM employees WHERE company_id=$1 AND id=$3`, companyID, runID, l.EmployeeID, l.Code, l.Name, l.Amount, l.Note)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return ErrNotFound
			}
			total += l.Amount
		}
		return activity.Log(ctx, tx, companyID, &accountID, "payroll.extra_lines.set", "payroll_run", runID.String(), map[string]any{"lines": len(in), "total": total})
	})
	if err != nil {
		return nil, err
	}
	return s.ListExtraLines(ctx, companyID, runID)
}

// GenerateLeaveEncashment (HR-PR-21) menambah/mengganti baris CUTI: sisa cuti tahun itu × upah tetap / divisor.
// Upah tetap = jumlah komponen pendapatan tetap karyawan. Pemakaian kuota mengikuti modul cuti
// (setengah hari = 0,5; izin telat/pulang cepat = 0).
func (s *Service) GenerateLeaveEncashment(ctx context.Context, companyID, accountID, runID uuid.UUID, in LeaveEncashmentInput) ([]ExtraLine, error) {
	if in.Divisor == 0 {
		in.Divisor = 30
	}
	if in.EmployeeIDs == nil {
		in.EmployeeIDs = []uuid.UUID{} // NULL membuat cardinality() NULL
	}
	if in.Year < 2000 || in.Year > 2100 || in.Divisor < 20 || in.Divisor > 31 {
		return nil, &InputError{Fields: map[string]string{"year": "tahun 2000–2100", "divisor": "20–31 (default 30)"}}
	}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if err := extraDraft(ctx, tx, companyID, runID); err != nil {
			return err
		}
		var typeID uuid.UUID
		var typeName string
		var quota float64
		q := `SELECT id, name, annual_quota_days FROM leave_types WHERE company_id=$1 AND `
		var err error
		if in.LeaveTypeID != nil {
			err = tx.QueryRow(ctx, q+`id=$2`, companyID, *in.LeaveTypeID).Scan(&typeID, &typeName, &quota)
		} else {
			err = tx.QueryRow(ctx, q+`upper(code)='CT'`, companyID).Scan(&typeID, &typeName, &quota)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if quota <= 0 {
			return &InputError{Fields: map[string]string{"leave_type_id": "jenis cuti tanpa kuota tidak bisa diuangkan"}}
		}
		rows, err := tx.Query(ctx, `SELECT e.id,
				$3::numeric - COALESCE((SELECT SUM(CASE r.duration WHEN 'full' THEN (LEAST(r.end_date, make_date($4,12,31)) - GREATEST(r.start_date, make_date($4,1,1)) + 1)::numeric
						WHEN 'half_am' THEN 0.5 WHEN 'half_pm' THEN 0.5 ELSE 0 END)
					FROM leave_requests r WHERE r.company_id=e.company_id AND r.employee_id=e.id AND r.leave_type_id=$2 AND r.status='approved'
					  AND r.start_date <= make_date($4,12,31) AND r.end_date >= make_date($4,1,1)), 0),
				COALESCE((SELECT SUM(esc.amount) FROM employee_salary_components esc JOIN payroll_components c ON c.id=esc.component_id
					WHERE esc.company_id=e.company_id AND esc.employee_id=e.id AND c.is_active AND c.type='earning' AND c.is_fixed), 0)
			FROM employees e WHERE e.company_id=$1 AND (cardinality($5::uuid[]) = 0 OR e.id = ANY($5::uuid[]))`,
			companyID, typeID, quota, in.Year, in.EmployeeIDs)
		if err != nil {
			return err
		}
		type gen struct {
			id     uuid.UUID
			days   float64
			amount int64
		}
		var gens []gen
		for rows.Next() {
			var g gen
			var wage int64
			if err := rows.Scan(&g.id, &g.days, &wage); err != nil {
				rows.Close()
				return err
			}
			if g.amount = encashAmount(g.days, wage, in.Divisor); g.amount > 0 {
				gens = append(gens, g)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM payroll_extra_lines WHERE company_id=$1 AND run_id=$2 AND code='CUTI'
			AND (cardinality($3::uuid[]) = 0 OR employee_id = ANY($3::uuid[]))`, companyID, runID, in.EmployeeIDs); err != nil {
			return err
		}
		for _, g := range gens {
			if _, err := tx.Exec(ctx, `INSERT INTO payroll_extra_lines (company_id, run_id, employee_id, code, name, amount, note) VALUES ($1,$2,$3,'CUTI',$4,$5,$6)`,
				companyID, runID, g.id, fmt.Sprintf("Tunjangan sisa %s %d", strings.ToLower(typeName), in.Year), g.amount,
				fmt.Sprintf("%s hari x upah tetap / %d", strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.1f", g.days), "0"), "."), in.Divisor)); err != nil {
				return err
			}
		}
		return activity.Log(ctx, tx, companyID, &accountID, "payroll.leave_encashment", "payroll_run", runID.String(),
			map[string]any{"year": in.Year, "leave_type_id": typeID, "divisor": in.Divisor, "employees": len(gens)})
	})
	if err != nil {
		return nil, err
	}
	return s.ListExtraLines(ctx, companyID, runID)
}

func runIDParam(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id run tidak valid.", nil)
		return uuid.Nil, false
	}
	return id, true
}

func (h *Handler) listExtraLines(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := runIDParam(w, r)
	if !ok {
		return
	}
	items, err := h.svc.ListExtraLines(r.Context(), p.CompanyID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) setExtraLines(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := runIDParam(w, r)
	if !ok {
		return
	}
	var in struct {
		Items []ExtraLineInput `json:"items"`
	}
	if err := httpx.DecodeLarge(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	items, err := h.svc.SetExtraLines(r.Context(), p.CompanyID, p.AccountID, id, in.Items)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) leaveEncashment(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := runIDParam(w, r)
	if !ok {
		return
	}
	var in LeaveEncashmentInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	items, err := h.svc.GenerateLeaveEncashment(r.Context(), p.CompanyID, p.AccountID, id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}
