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
	PPh       int64  `json:"pph"`   // PPh 21 yang dipotong (tanpa DTP)
	PPh26     int64  `json:"pph26"` // PPh 26 WNA non-residen
	Net       int64  `json:"net"`
}

// pph26Sub: PPh 26 dipotong per run (subquery).
const pph26Sub = `(SELECT COALESCE(SUM(i.pph21 - i.pph_dtp),0) FROM payroll_items i WHERE i.run_id=r.id AND i.tax_type='pph26')`

func (s *Service) ReportSummary(ctx context.Context, companyID uuid.UUID, year string) ([]ReportSummaryRow, error) {
	out := []ReportSummaryRow{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT r.period, r.run_type, r.run_no, r.ias_status,
			(SELECT count(*) FROM payroll_items i WHERE i.run_id=r.id), r.gross_total, r.deduction_total, r.pph_total - `+pph26Sub+`, `+pph26Sub+`, r.net_total
			FROM payroll_runs r WHERE r.company_id=$1 AND r.status='finalized' AND substr(r.period,1,4)=$2
			ORDER BY r.period, r.run_type`, companyID, year)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r ReportSummaryRow
			if err := rows.Scan(&r.Period, &r.RunType, &r.RunNo, &r.IASStatus, &r.Items, &r.Gross, &r.Deduction, &r.PPh, &r.PPh26, &r.Net); err != nil {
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
	PPh        int64  `json:"pph"` // PPh 21 yang dipotong (tanpa DTP)
	PPh26      int64  `json:"pph26"`
	Net        int64  `json:"net"`
}

func (s *Service) ReportByDepartment(ctx context.Context, companyID uuid.UUID, year string) ([]ReportDeptRow, error) {
	out := []ReportDeptRow{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT COALESCE(NULLIF(i.department_name,''),'Tanpa departemen'), count(DISTINCT i.employee_id),
			COALESCE(SUM(i.earnings_total),0), COALESCE(SUM(i.pph21 - i.pph_dtp) FILTER (WHERE i.tax_type='pph21'),0),
			COALESCE(SUM(i.pph21 - i.pph_dtp) FILTER (WHERE i.tax_type='pph26'),0), COALESCE(SUM(i.net_pay),0)
			FROM payroll_items i JOIN payroll_runs r ON r.id=i.run_id
			WHERE i.company_id=$1 AND r.status='finalized' AND substr(r.period,1,4)=$2
			GROUP BY 1 ORDER BY 1`, companyID, year)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r ReportDeptRow
			if err := rows.Scan(&r.Department, &r.Employees, &r.Gross, &r.PPh, &r.PPh26, &r.Net); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

type ReportPPhRow struct {
	EmployeeID     uuid.UUID `json:"employee_id"`
	EmployeeName   string    `json:"employee_name"`
	NPWP           string    `json:"npwp,omitempty"`
	PTKPStatus     string    `json:"ptkp_status"`
	Gross          int64     `json:"gross"` // bruto kena pajak (tanpa komponen tidak kena pajak)
	PPh            int64     `json:"pph"`
	Net            int64     `json:"net"`
	TaxType        string    `json:"tax_type"` // pph21 | pph26 (baris terpisah bila status pajak berubah di tahun berjalan)
	PPhDTP         int64     `json:"pph_dtp"`
	WithholderName string    `json:"withholder_name"`
	WithholderNPWP string    `json:"withholder_npwp"`
}

// reportWithholderJoins: pemotong karyawan = cabang → default → perusahaan (HR-PR-19).
const reportWithholderJoins = `
	LEFT JOIN employees e ON e.id=i.employee_id
	LEFT JOIN branches b ON b.id=e.branch_id
	LEFT JOIN tax_withholders wb ON wb.id=b.withholder_id
	LEFT JOIN tax_withholders wd ON wd.company_id=i.company_id AND wd.is_default
	LEFT JOIN companies c ON c.id=i.company_id`

func (s *Service) ReportPPh21(ctx context.Context, companyID uuid.UUID, year string) ([]ReportPPhRow, error) {
	out := []ReportPPhRow{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT i.employee_id, COALESCE(MAX(e.name), MAX(i.employee_name)), COALESCE(MAX(e.npwp),''),
			COALESCE(MAX(i.ptkp_status),''), COALESCE(SUM(i.earnings_total - i.nontaxable_total),0), COALESCE(SUM(i.pph21),0), COALESCE(SUM(i.net_pay),0),
			i.tax_type, COALESCE(SUM(i.pph_dtp),0),
			COALESCE(MAX(wb.name), MAX(wd.name), MAX(c.name), ''), COALESCE(MAX(wb.npwp), MAX(wd.npwp), MAX(COALESCE(c.npwp,'')), '')
			FROM payroll_items i JOIN payroll_runs r ON r.id=i.run_id`+reportWithholderJoins+`
			WHERE i.company_id=$1 AND r.status='finalized' AND substr(r.period,1,4)=$2
			GROUP BY i.employee_id, i.tax_type ORDER BY 2, i.tax_type`, companyID, year)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r ReportPPhRow
			if err := rows.Scan(&r.EmployeeID, &r.EmployeeName, &r.NPWP, &r.PTKPStatus, &r.Gross, &r.PPh, &r.Net, &r.TaxType, &r.PPhDTP, &r.WithholderName, &r.WithholderNPWP); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

// ReportPPh21ByWithholder: rekap PPh 21/26 setahun per pemotong (HR-PR-19, untuk pelaporan SPT masa per NPWP pemotong).
type ReportWithholderRow struct {
	WithholderName string `json:"withholder_name"`
	WithholderNPWP string `json:"withholder_npwp"`
	TaxType        string `json:"tax_type"`
	Employees      int    `json:"employees"`
	Gross          int64  `json:"gross"`
	PPh            int64  `json:"pph"`
	PPhDTP         int64  `json:"pph_dtp"`
	Net            int64  `json:"net"`
}

func (s *Service) ReportPPh21ByWithholder(ctx context.Context, companyID uuid.UUID, year string) ([]ReportWithholderRow, error) {
	out := []ReportWithholderRow{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT COALESCE(wb.name, wd.name, c.name, ''), COALESCE(wb.npwp, wd.npwp, COALESCE(c.npwp,'')), i.tax_type,
			count(DISTINCT i.employee_id), COALESCE(SUM(i.earnings_total - i.nontaxable_total),0), COALESCE(SUM(i.pph21),0), COALESCE(SUM(i.pph_dtp),0), COALESCE(SUM(i.net_pay),0)
			FROM payroll_items i JOIN payroll_runs r ON r.id=i.run_id`+reportWithholderJoins+`
			WHERE i.company_id=$1 AND r.status='finalized' AND substr(r.period,1,4)=$2
			GROUP BY 1, 2, 3 ORDER BY 1, 3`, companyID, year)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r ReportWithholderRow
			if err := rows.Scan(&r.WithholderName, &r.WithholderNPWP, &r.TaxType, &r.Employees, &r.Gross, &r.PPh, &r.PPhDTP, &r.Net); err != nil {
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

// ReportReimbursementRow: rekap reimbursement per karyawan dalam satu tahun (berdasarkan tanggal pengeluaran).
type ReportReimbursementRow struct {
	EmployeeName  string `json:"employee_name"`
	Requests      int    `json:"requests"`
	Pending       int    `json:"pending"`
	Approved      int    `json:"approved"`
	Rejected      int    `json:"rejected"`
	Paid          int    `json:"paid"` // jumlah pengajuan yang sudah masuk payroll (paid_run_id terisi)
	TotalApproved int64  `json:"total_approved"`
	TotalPaid     int64  `json:"total_paid"`
	TotalUnpaid   int64  `json:"total_unpaid"` // approved tetapi belum masuk payroll
}

// ReportReimbursements: rekap reimbursement per karyawan per tahun; pengajuan batal tidak dihitung.
func (s *Service) ReportReimbursements(ctx context.Context, companyID uuid.UUID, year string) ([]ReportReimbursementRow, error) {
	out := []ReportReimbursementRow{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT e.name, count(*),
			count(*) FILTER (WHERE r.status='pending'), count(*) FILTER (WHERE r.status='approved'), count(*) FILTER (WHERE r.status='rejected'),
			count(*) FILTER (WHERE r.paid_run_id IS NOT NULL),
			COALESCE(SUM(r.amount) FILTER (WHERE r.status='approved'),0),
			COALESCE(SUM(r.amount) FILTER (WHERE r.paid_run_id IS NOT NULL),0),
			COALESCE(SUM(r.amount) FILTER (WHERE r.status='approved' AND r.paid_run_id IS NULL),0)
			FROM reimbursements r JOIN employees e ON e.id=r.employee_id
			WHERE r.company_id=$1 AND r.status <> 'cancelled' AND to_char(r.expense_date,'YYYY')=$2
			GROUP BY e.id, e.name ORDER BY e.name`, companyID, year)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r ReportReimbursementRow
			if err := rows.Scan(&r.EmployeeName, &r.Requests, &r.Pending, &r.Approved, &r.Rejected, &r.Paid, &r.TotalApproved, &r.TotalPaid, &r.TotalUnpaid); err != nil {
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
	PPh    int64  `json:"pph"` // PPh 21 dipotong (tanpa DTP)
	PPh26  int64  `json:"pph26"`
	Net    int64  `json:"net"`
	BPJS   int64  `json:"bpjs_company"` // iuran BPJS porsi perusahaan (biaya di luar bruto gaji)
}

// ReportLaborCost: biaya tenaga kerja per bulan (gabungan run bulanan + THR dalam bulan yang sama).
func (s *Service) ReportLaborCost(ctx context.Context, companyID uuid.UUID, year string) ([]ReportCostRow, error) {
	out := []ReportCostRow{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT r.period, COALESCE(SUM((SELECT count(*) FROM payroll_items i WHERE i.run_id=r.id)),0),
			COALESCE(SUM(r.gross_total),0), COALESCE(SUM(r.pph_total - `+pph26Sub+`),0), COALESCE(SUM(`+pph26Sub+`),0), COALESCE(SUM(r.net_total),0),
			COALESCE(SUM((SELECT SUM(i.bpjs_company) FROM payroll_items i WHERE i.run_id=r.id)),0)
			FROM payroll_runs r WHERE r.company_id=$1 AND r.status='finalized' AND substr(r.period,1,4)=$2
			GROUP BY r.period ORDER BY r.period`, companyID, year)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r ReportCostRow
			if err := rows.Scan(&r.Period, &r.Items, &r.Gross, &r.PPh, &r.PPh26, &r.Net, &r.BPJS); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

// ReportBPJSRow: rekap iuran BPJS per karyawan per periode (untuk rekonsiliasi tagihan BPJS).
type ReportBPJSRow struct {
	Period       string `json:"period"`
	EmployeeName string `json:"employee_name"`
	Wage         int64  `json:"wage"`
	KesEmployee  int64  `json:"kes_employee"`
	KesCompany   int64  `json:"kes_company"`
	KesFamily    int64  `json:"kes_family"` // iuran keluarga tambahan (porsi karyawan)
	JHTEmployee  int64  `json:"jht_employee"`
	JHTCompany   int64  `json:"jht_company"`
	JKK          int64  `json:"jkk"`
	JKM          int64  `json:"jkm"`
	JPEmployee   int64  `json:"jp_employee"`
	JPCompany    int64  `json:"jp_company"`
	TotalEmp     int64  `json:"total_employee"`
	TotalCompany int64  `json:"total_company"`
	// JKPEligible: peserta Kesehatan + Ketenagakerjaan (JHT) sehingga tercakup Jaminan Kehilangan Pekerjaan.
	// Iuran JKP tidak dipotong dari gaji: dibayar pemerintah pusat + rekomposisi iuran JKK/JKM
	// (PP 37/2021 jo. PP 6/2025), jadi nominalnya tidak dihitung di sini.
	JKPEligible bool `json:"jkp_eligible"`
}

// bpjsRowFrom menjumlahkan iuran BPJS dari breakdown satu item payroll.
func bpjsRowFrom(bd []BreakdownItem) (r ReportBPJSRow) {
	for _, b := range bd {
		emp := b.Kind == "bpjs"
		if !emp && b.Kind != "bpjs_company" {
			continue
		}
		var slot *int64
		switch {
		case b.Code == BPJSKes && emp:
			slot = &r.KesEmployee
		case b.Code == BPJSKes:
			slot = &r.KesCompany
		case b.Code == BPJSKesFamily:
			slot = &r.KesFamily
		case b.Code == BPJSJHT && emp:
			slot = &r.JHTEmployee
		case b.Code == BPJSJHT:
			slot = &r.JHTCompany
		case b.Code == BPJSJKK:
			slot = &r.JKK
		case b.Code == BPJSJKM:
			slot = &r.JKM
		case b.Code == BPJSJP && emp:
			slot = &r.JPEmployee
		case b.Code == BPJSJP:
			slot = &r.JPCompany
		default:
			continue
		}
		*slot += b.Amount
		if emp {
			r.TotalEmp += b.Amount
		} else {
			r.TotalCompany += b.Amount
		}
	}
	r.JKPEligible = r.KesCompany > 0 && r.JHTCompany > 0
	return r
}

func (s *Service) ReportBPJS(ctx context.Context, companyID uuid.UUID, year string) ([]ReportBPJSRow, error) {
	out := []ReportBPJSRow{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT r.period, i.employee_name, i.base_salary, i.breakdown
			FROM payroll_items i JOIN payroll_runs r ON r.id=i.run_id
			WHERE i.company_id=$1 AND r.status='finalized' AND r.run_type='monthly' AND substr(r.period,1,4)=$2
			ORDER BY r.period, i.employee_name`, companyID, year)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var period, name string
			var wage int64
			var bd []BreakdownItem
			if err := rows.Scan(&period, &name, &wage, &bd); err != nil {
				return err
			}
			r := bpjsRowFrom(bd)
			if r.TotalEmp == 0 && r.TotalCompany == 0 {
				continue
			}
			r.Period, r.EmployeeName, r.Wage = period, name, wage
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}
