package payroll

// Alat bantu sebelum & sesudah finalisasi: pemeriksaan run, hapus draft, unduh semua slip,
// daftar gaji semua karyawan, penyesuaian gaji massal, dan ubah komponen.

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/clock"
	"eraya-hr/backend/internal/platform/httpx"
	"eraya-hr/backend/internal/platform/validate"
)

// ReviewIssue: hal yang perlu dicek; names = karyawan terkait. Tidak ada yang memblokir finalisasi.
type ReviewIssue struct {
	Code  string   `json:"code"` // no_salary | non_positive | no_bank | no_ptkp | pending_* | period_open
	Names []string `json:"names"`
}

type PreviousPay struct {
	EmployeeID   *uuid.UUID `json:"employee_id"` // null = karyawan sudah dihapus permanen
	EmployeeName string     `json:"employee_name"`
	NetPay       int64      `json:"net_pay"`
}

type RunReview struct {
	Issues         []ReviewIssue `json:"issues"`
	PreviousPeriod string        `json:"previous_period"` // run bulanan final sebelumnya; kosong = tidak ada pembanding
	Previous       []PreviousPay `json:"previous"`
}

// Tiap kueri: $1 perusahaan, $2 run, $3/$4 awal/akhir periode; hasil nama karyawan.
var reviewChecks = []struct{ code, sql string }{
	{"no_salary", `SELECT e.name FROM employees e WHERE e.company_id=$1 AND $2::uuid IS NOT NULL AND e.status='active' AND $3::date IS NOT NULL AND e.join_date <= $4::date
		AND NOT EXISTS (SELECT 1 FROM employee_salary_components s JOIN payroll_components c ON c.id=s.component_id
			WHERE s.company_id=$1 AND s.employee_id=e.id AND c.is_active) ORDER BY 1`},
	{"non_positive", `SELECT employee_name FROM payroll_items WHERE company_id=$1 AND run_id=$2 AND net_pay <= 0 AND $3::date <= $4::date ORDER BY 1`},
	{"no_bank", `SELECT i.employee_name FROM payroll_items i JOIN employees e ON e.id=i.employee_id
		WHERE i.company_id=$1 AND i.run_id=$2 AND i.net_pay > 0 AND $3::date <= $4::date AND (COALESCE(e.bank_name,'')='' OR COALESCE(e.bank_account_no,'')='') ORDER BY 1`},
	{"no_ptkp", `SELECT i.employee_name FROM payroll_items i JOIN employees e ON e.id=i.employee_id
		WHERE i.company_id=$1 AND i.run_id=$2 AND $3::date <= $4::date AND COALESCE(e.ptkp_status,'')='' AND e.tax_residency='resident' ORDER BY 1`},
	{"pending_overtime", `SELECT DISTINCT e.name FROM overtime_requests o JOIN employees e ON e.id=o.employee_id
		WHERE o.company_id=$1 AND $2::uuid IS NOT NULL AND o.status='pending' AND o.date BETWEEN $3::date AND $4::date ORDER BY 1`},
	{"pending_reimbursement", `SELECT DISTINCT e.name FROM reimbursements r JOIN employees e ON e.id=r.employee_id
		WHERE r.company_id=$1 AND $2::uuid IS NOT NULL AND r.status='pending' AND r.expense_date BETWEEN $3::date AND $4::date ORDER BY 1`},
	{"pending_leave", `SELECT DISTINCT e.name FROM leave_requests l JOIN employees e ON e.id=l.employee_id
		WHERE l.company_id=$1 AND $2::uuid IS NOT NULL AND l.status='pending' AND l.start_date <= $4::date AND l.end_date >= $3::date ORDER BY 1`},
	{"pending_correction", `SELECT DISTINCT e.name FROM attendance_corrections c JOIN employees e ON e.id=c.employee_id
		WHERE c.company_id=$1 AND $2::uuid IS NOT NULL AND c.status='pending' AND c.date BETWEEN $3::date AND $4::date ORDER BY 1`},
}

// Pengajuan pending dan gaji kosong hanya memengaruhi jenis run yang membacanya.
func reviewApplies(code, runType string) bool {
	switch {
	case strings.HasPrefix(code, "pending_"), code == "period_open":
		return runType == "monthly"
	case code == "no_salary":
		return runType != "extra"
	}
	return true
}

func (s *Service) ReviewRun(ctx context.Context, companyID, runID uuid.UUID) (RunReview, error) {
	out := RunReview{Issues: []ReviewIssue{}, Previous: []PreviousPay{}}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		run, err := scanRun(tx.QueryRow(ctx, `SELECT `+runCols+` FROM payroll_runs r WHERE r.company_id=$1 AND r.id=$2`, companyID, runID))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		start, end := periodBounds(run.Period)
		if run.Status == "draft" {
			if reviewApplies("period_open", run.RunType) && clock.DateIn(clock.Now(), clock.Jakarta()) < dateStr(end) {
				out.Issues = append(out.Issues, ReviewIssue{Code: "period_open", Names: []string{}})
			}
			for _, c := range reviewChecks {
				if !reviewApplies(c.code, run.RunType) {
					continue
				}
				rows, err := tx.Query(ctx, c.sql, companyID, runID, dateStr(start), dateStr(end))
				if err != nil {
					return fmt.Errorf("%s: %w", c.code, err)
				}
				names, err := pgx.CollectRows(rows, pgx.RowTo[string])
				if err != nil {
					return fmt.Errorf("%s: %w", c.code, err)
				}
				if len(names) > 0 {
					out.Issues = append(out.Issues, ReviewIssue{Code: c.code, Names: names})
				}
			}
		}
		if run.RunType != "monthly" {
			return nil
		}
		var prevID uuid.UUID
		err = tx.QueryRow(ctx, `SELECT id, period FROM payroll_runs WHERE company_id=$1 AND run_type='monthly' AND status='finalized' AND period < $2 ORDER BY period DESC LIMIT 1`,
			companyID, run.Period).Scan(&prevID, &out.PreviousPeriod)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT employee_id, employee_name, net_pay FROM payroll_items WHERE company_id=$1 AND run_id=$2 ORDER BY employee_name`, companyID, prevID)
		if err != nil {
			return err
		}
		out.Previous, err = pgx.CollectRows(rows, pgx.RowToStructByPos[PreviousPay])
		return err
	})
	return out, err
}

// DeleteRun menghapus run draft beserta itemnya; run final harus dibatalkan lewat CancelRun.
func (s *Service) DeleteRun(ctx context.Context, companyID, accountID, runID uuid.UUID) error {
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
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
		if _, err := tx.Exec(ctx, `DELETE FROM payroll_runs WHERE company_id=$1 AND id=$2`, companyID, runID); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "payroll.run.delete", "payroll_run", runID.String(), map[string]any{"period": period, "run_no": runNo})
	})
}

// PayslipsZip: semua slip PDF satu run final.
func (s *Service) PayslipsZip(ctx context.Context, companyID, runID uuid.UUID) ([]byte, string, error) {
	d, err := s.GetRun(ctx, companyID, runID)
	if err != nil {
		return nil, "", err
	}
	if d.Run.Status != "finalized" {
		return nil, "", ErrInvalidState
	}
	layout, err := s.GetPayslipLayout(ctx, companyID)
	if err != nil {
		return nil, "", err
	}
	name := s.companyName(ctx, companyID)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for i, it := range d.Items {
		it.Period, it.RunType = d.Run.Period, d.Run.RunType
		pdf, err := renderPayslipPDF(name, it, layout)
		if err != nil {
			return nil, "", err
		}
		// Nomor urut di depan: nama karyawan bisa sama.
		w, err := zw.Create(fmt.Sprintf("%03d-%s", i+1, payslipFilename(it)))
		if err != nil {
			return nil, "", err
		}
		if _, err := w.Write(pdf); err != nil {
			return nil, "", err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), safeFilename("slip-gaji-"+d.Run.Period+"-"+d.Run.RunNo) + ".zip", nil
}

// ---- Gaji semua karyawan ----

type EmployeeSalary struct {
	EmployeeID      uuid.UUID        `json:"employee_id"`
	EmployeeNo      string           `json:"employee_no"`
	Name            string           `json:"name"`
	Department      string           `json:"department"`
	PTKPStatus      string           `json:"ptkp_status"`
	BPJSFamilyExtra int              `json:"bpjs_family_extra"`
	Amounts         map[string]int64 `json:"amounts"` // component_id → nominal, termasuk komponen nonaktif
}

func (s *Service) ListSalaries(ctx context.Context, companyID uuid.UUID) ([]EmployeeSalary, error) {
	var out []EmployeeSalary
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT e.id, e.employee_no, e.name, COALESCE(d.name,''), COALESCE(e.ptkp_status,''), e.bpjs_family_extra::int,
				COALESCE((SELECT jsonb_object_agg(s.component_id, s.amount) FROM employee_salary_components s WHERE s.company_id=$1 AND s.employee_id=e.id),'{}')
			FROM employees e LEFT JOIN departments d ON d.id=e.department_id
			WHERE e.company_id=$1 AND e.status='active' ORDER BY e.name, e.employee_no`, companyID)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowToStructByPos[EmployeeSalary])
		return err
	})
	return out, err
}

// SalaryAdjust: percent = naik/turun persen, add = tambah/kurangi rupiah, set = tetapkan nominal.
type SalaryAdjust struct {
	ComponentID uuid.UUID   `json:"component_id"`
	EmployeeIDs []uuid.UUID `json:"employee_ids"`
	Mode        string      `json:"mode"`
	Value       float64     `json:"value"`
}

// AdjustSalaries mengubah satu komponen untuk banyak karyawan. percent/add hanya menyentuh yang sudah punya komponen itu.
func (s *Service) AdjustSalaries(ctx context.Context, companyID, accountID uuid.UUID, in SalaryAdjust) (int64, error) {
	e := validate.Errors{}
	if len(in.EmployeeIDs) == 0 {
		e.Add("employee_ids", "pilih minimal satu karyawan")
	}
	switch in.Mode {
	case "percent":
		if in.Value <= -100 || in.Value > 100 || in.Value == 0 {
			e.Add("value", "persen lebih dari -100 sampai 100, bukan 0")
		}
	case "add":
		if in.Value == 0 || in.Value != float64(int64(in.Value)) || in.Value > 1e12 || in.Value < -1e12 {
			e.Add("value", "rupiah bulat, bukan 0")
		}
	case "set":
		if in.Value < 0 || in.Value != float64(int64(in.Value)) || in.Value > 1e12 {
			e.Add("value", "rupiah bulat, minimal 0")
		}
	default:
		e.Add("mode", "pilih percent, add, atau set")
	}
	if !e.OK() {
		return 0, &InputError{Fields: e}
	}
	var n int64
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM payroll_components WHERE company_id=$1 AND id=$2 AND is_active)`, companyID, in.ComponentID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return inputErr(map[string]string{"component_id": "komponen tidak ditemukan atau nonaktif"})
		}
		sql := `UPDATE employee_salary_components SET amount=GREATEST(0, amount + $4::float8::bigint), updated_at=now()
			WHERE company_id=$1 AND component_id=$2 AND employee_id=ANY($3)`
		switch in.Mode {
		case "percent":
			sql = `UPDATE employee_salary_components SET amount=round(amount * (100 + $4::float8::numeric) / 100)::bigint, updated_at=now()
				WHERE company_id=$1 AND component_id=$2 AND employee_id=ANY($3)`
		case "set":
			sql = `INSERT INTO employee_salary_components (company_id, component_id, employee_id, amount)
				SELECT $1, $2, id, $4::float8::bigint FROM employees WHERE company_id=$1 AND id=ANY($3)
				ON CONFLICT (company_id, employee_id, component_id) DO UPDATE SET amount=EXCLUDED.amount, updated_at=now()`
		}
		tag, err := tx.Exec(ctx, sql, companyID, in.ComponentID, in.EmployeeIDs, in.Value)
		if err != nil {
			return err
		}
		n = tag.RowsAffected()
		return activity.Log(ctx, tx, companyID, &accountID, "payroll.salary.adjust", "payroll_component", in.ComponentID.String(),
			map[string]any{"mode": in.Mode, "value": in.Value, "employee_ids": in.EmployeeIDs, "updated": n})
	})
	return n, err
}

type ComponentUpdate struct {
	Name      string `json:"name"`
	IsFixed   bool   `json:"is_fixed"`
	IsTaxable bool   `json:"is_taxable"`
	IsActive  bool   `json:"is_active"`
}

// UpdateComponent: kode dan jenis tetap karena sudah tercatat di slip lama.
func (s *Service) UpdateComponent(ctx context.Context, companyID, accountID, id uuid.UUID, in ComponentUpdate) (Component, error) {
	in.Name = strings.TrimSpace(in.Name)
	e := validate.Errors{}
	validate.Required(e, "name", in.Name)
	validate.MaxLen(e, "name", in.Name, 100)
	if !e.OK() {
		return Component{}, &InputError{Fields: e}
	}
	var c Component
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `UPDATE payroll_components SET name=$3, is_fixed=$4, is_taxable=$5, is_active=$6 WHERE company_id=$1 AND id=$2
			RETURNING id, code, name, type, is_fixed, is_taxable, sort_order, is_active`, companyID, id, in.Name, in.IsFixed, in.IsTaxable, in.IsActive).
			Scan(&c.ID, &c.Code, &c.Name, &c.Type, &c.IsFixed, &c.IsTaxable, &c.SortOrder, &c.IsActive)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if c.Code == "GP" && !(c.IsActive && c.IsFixed) {
			return inputErr(map[string]string{"is_active": "Gaji Pokok (GP) dipakai hitung lembur dan BPJS, harus tetap aktif"})
		}
		if c.Code == "GP" && !c.IsTaxable {
			return inputErr(map[string]string{"is_taxable": "Gaji Pokok (GP) selalu kena pajak"})
		}
		return activity.Log(ctx, tx, companyID, &accountID, "payroll.component.update", "payroll_component", id.String(), in)
	})
	return c, err
}

// ---- HTTP ----

func (h *Handler) reviewRun(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := runIDParam(w, r)
	if !ok {
		return
	}
	res, err := h.svc.ReviewRun(r.Context(), p.CompanyID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, res)
}

func (h *Handler) deleteRun(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := runIDParam(w, r)
	if !ok {
		return
	}
	if err := h.svc.DeleteRun(r.Context(), p.CompanyID, p.AccountID, id); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) payslipsZip(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := runIDParam(w, r)
	if !ok {
		return
	}
	data, name, err := h.svc.PayslipsZip(r.Context(), p.CompanyID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	_, _ = w.Write(data)
}

func (h *Handler) listSalaries(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.ListSalaries(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) adjustSalaries(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in SalaryAdjust
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	n, err := h.svc.AdjustSalaries(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"updated": n})
}

func (h *Handler) updateComponent(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := idParam(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id komponen tidak valid.", nil)
		return
	}
	var in ComponentUpdate
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	c, err := h.svc.UpdateComponent(r.Context(), p.CompanyID, p.AccountID, id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, c)
}
