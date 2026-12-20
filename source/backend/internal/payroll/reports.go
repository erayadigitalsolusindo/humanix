package payroll

import (
	"context"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/clock"
)

// ---- Laporan payroll (hanya run finalized) ----

func parseReportYear(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return strconv.Itoa(clock.Now().In(clock.Jakarta()).Year()), nil
	}
	if len(raw) != 4 {
		return "", inputErr(map[string]string{"year": "format YYYY"})
	}
	if _, err := strconv.Atoi(raw); err != nil {
		return "", inputErr(map[string]string{"year": "format YYYY"})
	}
	return raw, nil
}

type ReportSummaryRow struct {
	Period    string `json:"period"`
	RunType   string `json:"run_type"`
	RunNo     string `json:"run_no"`
	IASStatus string `json:"ias_status"`
	Items     int    `json:"items"`
	Gross     int64  `json:"gross"`
	Deduction int64  `json:"deduction"`
	PPh       int64  `json:"pph"`
	Net       int64  `json:"net"`
}

func (s *Service) ReportSummary(ctx context.Context, companyID uuid.UUID, year string) ([]ReportSummaryRow, error) {
	out := []ReportSummaryRow{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT r.period, r.run_type, r.run_no, r.ias_status,
			(SELECT count(*) FROM payroll_items i WHERE i.run_id=r.id), r.gross_total, r.deduction_total, r.pph_total, r.net_total
			FROM payroll_runs r WHERE r.company_id=$1 AND r.status='finalized' AND substr(r.period,1,4)=$2
			ORDER BY r.period, r.run_type`, companyID, year)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r ReportSummaryRow
			if err := rows.Scan(&r.Period, &r.RunType, &r.RunNo, &r.IASStatus, &r.Items, &r.Gross, &r.Deduction, &r.PPh, &r.Net); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

type ReportDeptRow struct {
	Department string `json:"department"`
	Employees  int    `json:"employees"`
	Gross      int64  `json:"gross"`
	PPh        int64  `json:"pph"`
	Net        int64  `json:"net"`
}

func (s *Service) ReportByDepartment(ctx context.Context, companyID uuid.UUID, year string) ([]ReportDeptRow, error) {
	out := []ReportDeptRow{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT COALESCE(NULLIF(i.department_name,''),'Tanpa departemen'), count(DISTINCT i.employee_id),
			COALESCE(SUM(i.earnings_total),0), COALESCE(SUM(i.pph21),0), COALESCE(SUM(i.net_pay),0)
			FROM payroll_items i JOIN payroll_runs r ON r.id=i.run_id
			WHERE i.company_id=$1 AND r.status='finalized' AND substr(r.period,1,4)=$2
			GROUP BY 1 ORDER BY 1`, companyID, year)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r ReportDeptRow
			if err := rows.Scan(&r.Department, &r.Employees, &r.Gross, &r.PPh, &r.Net); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

type ReportPPhRow struct {
	EmployeeID   uuid.UUID `json:"employee_id"`
	EmployeeName string    `json:"employee_name"`
	NPWP         string    `json:"npwp,omitempty"`
	PTKPStatus   string    `json:"ptkp_status"`
	Gross        int64     `json:"gross"`
	PPh          int64     `json:"pph"`
	Net          int64     `json:"net"`
}

func (s *Service) ReportPPh21(ctx context.Context, companyID uuid.UUID, year string) ([]ReportPPhRow, error) {
	out := []ReportPPhRow{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT i.employee_id, COALESCE(MAX(e.name), MAX(i.employee_name)), COALESCE(MAX(e.npwp),''),
			COALESCE(MAX(i.ptkp_status),''), COALESCE(SUM(i.earnings_total),0), COALESCE(SUM(i.pph21),0), COALESCE(SUM(i.net_pay),0)
			FROM payroll_items i JOIN payroll_runs r ON r.id=i.run_id LEFT JOIN employees e ON e.id=i.employee_id
			WHERE i.company_id=$1 AND r.status='finalized' AND substr(r.period,1,4)=$2
			GROUP BY i.employee_id ORDER BY 2`, companyID, year)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r ReportPPhRow
			if err := rows.Scan(&r.EmployeeID, &r.EmployeeName, &r.NPWP, &r.PTKPStatus, &r.Gross, &r.PPh, &r.Net); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

type ReportOvertimeRow struct {
	EmployeeName string  `json:"employee_name"`
	Requests     int     `json:"requests"`
	Hours        float64 `json:"hours"`
	Amount       int64   `json:"amount"`
}

func (s *Service) ReportOvertime(ctx context.Context, companyID uuid.UUID, year string) ([]ReportOvertimeRow, error) {
	out := []ReportOvertimeRow{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT e.name, count(*), COALESCE(SUM(o.hours),0)::float8, COALESCE(SUM(o.amount),0)
			FROM overtime_requests o JOIN employees e ON e.id=o.employee_id
			WHERE o.company_id=$1 AND o.status='approved' AND to_char(o.date,'YYYY')=$2
			GROUP BY e.id, e.name ORDER BY e.name`, companyID, year)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r ReportOvertimeRow
			if err := rows.Scan(&r.EmployeeName, &r.Requests, &r.Hours, &r.Amount); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

type ReportCashAdvanceRow struct {
	EmployeeName     string `json:"employee_name"`
	Amount           int64  `json:"amount"`
	MonthlyDeduction int64  `json:"monthly_deduction"`
	Remaining        int64  `json:"remaining"`
	Paid             int64  `json:"paid"`
	Status           string `json:"status"`
	Note             string `json:"note,omitempty"`
}

func (s *Service) ReportCashAdvances(ctx context.Context, companyID uuid.UUID) ([]ReportCashAdvanceRow, error) {
	out := []ReportCashAdvanceRow{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT e.name, a.amount, a.monthly_deduction, a.remaining, GREATEST(0, a.amount - a.remaining), a.status, COALESCE(a.note,'')
			FROM cash_advances a JOIN employees e ON e.id=a.employee_id
			WHERE a.company_id=$1 ORDER BY e.name, a.created_at DESC`, companyID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r ReportCashAdvanceRow
			if err := rows.Scan(&r.EmployeeName, &r.Amount, &r.MonthlyDeduction, &r.Remaining, &r.Paid, &r.Status, &r.Note); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

type ReportCostRow struct {
	Period string `json:"period"`
	Items  int    `json:"items"`
	Gross  int64  `json:"gross"`
	PPh    int64  `json:"pph"`
	Net    int64  `json:"net"`
}

// ReportLaborCost: biaya tenaga kerja per bulan (gabungan run bulanan + THR dalam bulan yang sama).
func (s *Service) ReportLaborCost(ctx context.Context, companyID uuid.UUID, year string) ([]ReportCostRow, error) {
	out := []ReportCostRow{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT r.period, COALESCE(SUM((SELECT count(*) FROM payroll_items i WHERE i.run_id=r.id)),0),
			COALESCE(SUM(r.gross_total),0), COALESCE(SUM(r.pph_total),0), COALESCE(SUM(r.net_total),0)
			FROM payroll_runs r WHERE r.company_id=$1 AND r.status='finalized' AND substr(r.period,1,4)=$2
			GROUP BY r.period ORDER BY r.period`, companyID, year)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r ReportCostRow
			if err := rows.Scan(&r.Period, &r.Items, &r.Gross, &r.PPh, &r.Net); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}
