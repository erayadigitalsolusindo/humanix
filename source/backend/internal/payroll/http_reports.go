package payroll

import (
	"encoding/csv"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/platform/httpx"
)

func writeCSV(w http.ResponseWriter, filename string, header []string, rows [][]string) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.WriteHeader(http.StatusOK)
	cw := csv.NewWriter(w)
	_ = cw.Write(header)
	for _, r := range rows {
		_ = cw.Write(r)
	}
	cw.Flush()
}

func int64s(v int64) string { return strconv.FormatInt(v, 10) }

// report melayani GET /api/v1/payroll-reports/{summary|departments|pph21|overtime|cash-advances|cost}?year=YYYY&format=csv
func (h *Handler) report(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	report := chi.URLParam(r, "report")
	year, err := parseReportYear(r.URL.Query().Get("year"))
	if err != nil {
		writeErr(w, err)
		return
	}
	asCSV := strings.EqualFold(r.URL.Query().Get("format"), "csv")

	switch report {
	case "summary":
		items, err := h.svc.ReportSummary(r.Context(), p.CompanyID, year)
		if err != nil {
			writeErr(w, err)
			return
		}
		if asCSV {
			rows := make([][]string, 0, len(items))
			for _, it := range items {
				rows = append(rows, []string{it.Period, it.RunType, it.RunNo, it.IASStatus, strconv.Itoa(it.Items), int64s(it.Gross), int64s(it.Deduction), int64s(it.PPh), int64s(it.Net)})
			}
			writeCSV(w, "laporan-ringkasan-gaji-"+year+".csv", []string{"periode", "jenis", "run_no", "ias_status", "karyawan", "bruto", "potongan", "pph21", "bersih"}, rows)
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"year": year, "items": items})
	case "departments":
		items, err := h.svc.ReportByDepartment(r.Context(), p.CompanyID, year)
		if err != nil {
			writeErr(w, err)
			return
		}
		if asCSV {
			rows := make([][]string, 0, len(items))
			for _, it := range items {
				rows = append(rows, []string{it.Department, strconv.Itoa(it.Employees), int64s(it.Gross), int64s(it.PPh), int64s(it.Net)})
			}
			writeCSV(w, "laporan-per-departemen-"+year+".csv", []string{"departemen", "karyawan", "bruto", "pph21", "bersih"}, rows)
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"year": year, "items": items})
	case "pph21":
		items, err := h.svc.ReportPPh21(r.Context(), p.CompanyID, year)
		if err != nil {
			writeErr(w, err)
			return
		}
		if asCSV {
			rows := make([][]string, 0, len(items))
			for _, it := range items {
				rows = append(rows, []string{it.EmployeeName, it.NPWP, it.PTKPStatus, int64s(it.Gross), int64s(it.PPh), int64s(it.Net)})
			}
			writeCSV(w, "rekap-pph21-"+year+".csv", []string{"nama", "npwp", "ptkp", "bruto", "pph21", "bersih"}, rows)
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"year": year, "items": items})
	case "overtime":
		items, err := h.svc.ReportOvertime(r.Context(), p.CompanyID, year)
		if err != nil {
			writeErr(w, err)
			return
		}
		if asCSV {
			rows := make([][]string, 0, len(items))
			for _, it := range items {
				rows = append(rows, []string{it.EmployeeName, strconv.Itoa(it.Requests), strconv.FormatFloat(it.Hours, 'f', 2, 64), int64s(it.Amount)})
			}
			writeCSV(w, "rekap-lembur-"+year+".csv", []string{"nama", "pengajuan", "jam", "upah"}, rows)
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"year": year, "items": items})
	case "cash-advances":
		items, err := h.svc.ReportCashAdvances(r.Context(), p.CompanyID)
		if err != nil {
			writeErr(w, err)
			return
		}
		if asCSV {
			rows := make([][]string, 0, len(items))
			for _, it := range items {
				rows = append(rows, []string{it.EmployeeName, int64s(it.Amount), int64s(it.MonthlyDeduction), int64s(it.Paid), int64s(it.Remaining), it.Status, it.Note})
			}
			writeCSV(w, "rekap-kasbon.csv", []string{"nama", "kasbon", "cicilan_bulanan", "sudah_dibayar", "sisa", "status", "catatan"}, rows)
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
	case "cost":
		items, err := h.svc.ReportLaborCost(r.Context(), p.CompanyID, year)
		if err != nil {
			writeErr(w, err)
			return
		}
		if asCSV {
			rows := make([][]string, 0, len(items))
			for _, it := range items {
				rows = append(rows, []string{it.Period, strconv.Itoa(it.Items), int64s(it.Gross), int64s(it.PPh), int64s(it.Net), int64s(it.BPJS)})
			}
			writeCSV(w, "biaya-tenaga-kerja-"+year+".csv", []string{"periode", "karyawan", "bruto", "pph21", "bersih", "bpjs_perusahaan"}, rows)
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"year": year, "items": items})
	case "bpjs":
		items, err := h.svc.ReportBPJS(r.Context(), p.CompanyID, year)
		if err != nil {
			writeErr(w, err)
			return
		}
		if asCSV {
			rows := make([][]string, 0, len(items))
			for _, it := range items {
				rows = append(rows, []string{it.Period, it.EmployeeName, int64s(it.Wage), int64s(it.KesEmployee), int64s(it.KesCompany),
					int64s(it.JHTEmployee), int64s(it.JHTCompany), int64s(it.JKK), int64s(it.JKM), int64s(it.JPEmployee), int64s(it.JPCompany),
					int64s(it.TotalEmp), int64s(it.TotalCompany)})
			}
			writeCSV(w, "rekap-bpjs-"+year+".csv", []string{"periode", "nama", "upah", "kes_karyawan", "kes_perusahaan", "jht_karyawan", "jht_perusahaan",
				"jkk", "jkm", "jp_karyawan", "jp_perusahaan", "total_karyawan", "total_perusahaan"}, rows)
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"year": year, "items": items})
	default:
		httpx.Error(w, http.StatusNotFound, "HR-REQ-003", "Jenis laporan tidak dikenal.", nil)
	}
}

func (h *Handler) listReimbursements(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.ListReimbursements(r.Context(), p.CompanyID, r.URL.Query().Get("status"))
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createReimbursement(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in ReimbursementInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.CreateReimbursement(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, item)
}

type reimburseReviewInput struct {
	Note string `json:"note"`
}

func (h *Handler) reviewReimbursement(approve bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := auth.From(r.Context())
		id, ok := idParam(r)
		if !ok {
			httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id reimbursement tidak valid.", nil)
			return
		}
		var in reimburseReviewInput
		_ = httpx.Decode(r, &in) // body opsional
		item, err := h.svc.ReviewReimbursement(r.Context(), p.CompanyID, p.AccountID, id, approve, in.Note)
		if err != nil {
			writeErr(w, err)
			return
		}
		httpx.JSON(w, http.StatusOK, item)
	}
}

func (h *Handler) myReimbursements(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.ListMyReimbursements(r.Context(), p.CompanyID, p.AccountID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createMyReimbursement(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in ReimbursementInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	in.EmployeeID = nil // selalu karyawan milik akun sendiri
	item, err := h.svc.CreateReimbursement(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, item)
}

func (h *Handler) listA1(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	year, err := parseReportYear(r.URL.Query().Get("year"))
	if err != nil {
		writeErr(w, err)
		return
	}
	items, err := h.svc.ListA1(r.Context(), p.CompanyID, year)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"year": year, "items": items})
}

func (h *Handler) issueA1(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in struct {
		Year string `json:"year"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	year, err := parseReportYear(in.Year)
	if err != nil {
		writeErr(w, err)
		return
	}
	items, err := h.svc.IssueA1(r.Context(), p.CompanyID, p.AccountID, year)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"year": year, "items": items})
}

func (h *Handler) a1PDF(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	year, err := parseReportYear(r.URL.Query().Get("year"))
	if err != nil {
		writeErr(w, err)
		return
	}
	empID, err := uuid.Parse(strings.TrimSpace(r.URL.Query().Get("employee_id")))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "employee_id tidak valid.", nil)
		return
	}
	data, name, err := h.svc.A1PDF(r.Context(), p.CompanyID, year, empID)
	if err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (h *Handler) a1CSV(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	year, err := parseReportYear(r.URL.Query().Get("year"))
	if err != nil {
		writeErr(w, err)
		return
	}
	items, err := h.svc.ListA1(r.Context(), p.CompanyID, year)
	if err != nil {
		writeErr(w, err)
		return
	}
	rows := make([][]string, 0, len(items))
	for _, it := range items {
		rows = append(rows, []string{
			it.Number, it.EmployeeName, it.NPWP, it.PTKPStatus, strconv.Itoa(it.Months),
			int64s(it.BPJSPremium), int64s(it.Gross), int64s(it.BiayaJabatan), int64s(it.Pension), int64s(it.Net), int64s(it.PKP),
			int64s(it.PPhTerutang), int64s(it.PPhWithheld), int64s(it.NetPay),
		})
	}
	writeCSV(w, "1721-A1-"+year+".csv",
		[]string{"nomor", "nama", "npwp", "ptkp", "bulan", "premi_bpjs", "bruto", "biaya_jabatan", "iuran_jht_jp", "neto", "pkp", "pph_terutang", "pph_dipotong", "take_home_pay"}, rows)
}
