package payroll

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"eraya-hr/backend/internal/approval"
	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/employee"
	"eraya-hr/backend/internal/integration/ias"
	"eraya-hr/backend/internal/platform/clock"
	"eraya-hr/backend/internal/platform/httpx"
)

type Handler struct {
	svc  *Service
	auth *auth.Service
}

func NewHandler(svc *Service, authSvc *auth.Service) *Handler {
	return &Handler{svc: svc, auth: authSvc}
}

func (h *Handler) Routes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(h.auth.Authenticate)
		// Komponen gaji
		r.With(auth.Require("payroll", "view")).Get("/api/v1/payroll-components", h.listComponents)
		r.With(auth.Require("payroll", "edit")).Post("/api/v1/payroll-components", h.createComponent)
		r.With(auth.Require("payroll", "edit")).Put("/api/v1/payroll-components/{id}", h.updateComponent)
		// Gaji karyawan
		r.With(auth.Require("payroll", "view")).Get("/api/v1/payroll-salaries", h.listSalaries)
		r.With(auth.Require("payroll", "edit")).Post("/api/v1/payroll-salaries/adjust", h.adjustSalaries)
		r.With(auth.Require("payroll", "view")).Get("/api/v1/employees/{id}/salary", h.getSalary)
		r.With(auth.Require("payroll", "edit")).Put("/api/v1/employees/{id}/salary", h.setSalary)
		// Lembur
		r.With(auth.Require("overtime", "view")).Get("/api/v1/overtime-requests", h.listOvertime)
		r.With(auth.Require("overtime", "create")).Post("/api/v1/overtime-requests", h.createOvertime)
		// Izin approve/reject lembur & reimbursement dicek di service: penyetuju tahap alur, atau overtime:/reimbursements:approve bila tanpa alur.
		r.Post("/api/v1/overtime-requests/{id}/approve", h.reviewOvertime(true))
		r.Post("/api/v1/overtime-requests/{id}/reject", h.reviewOvertime(false))
		// Kasbon
		r.With(auth.Require("cash_advances", "view")).Get("/api/v1/cash-advances", h.listAdvances)
		r.With(auth.Require("cash_advances", "create")).Post("/api/v1/cash-advances", h.createAdvance)
		// Kasbon ESS: izin dicek di service (penyetuju tahap, atau cash_advances:approve bila tanpa alur).
		r.Post("/api/v1/cash-advances/{id}/approve", h.reviewAdvance(true))
		r.Post("/api/v1/cash-advances/{id}/reject", h.reviewAdvance(false))
		// Run payroll
		r.With(auth.Require("payroll", "view")).Get("/api/v1/payroll-runs", h.listRuns)
		r.With(auth.Require("payroll", "create")).Post("/api/v1/payroll-runs", h.createRun)
		r.With(auth.Require("payroll", "view")).Get("/api/v1/payroll-runs/{id}", h.getRun)
		r.With(auth.Require("payroll", "edit")).Post("/api/v1/payroll-runs/{id}/calculate", h.calculate)
		r.With(auth.Require("payroll", "edit")).Delete("/api/v1/payroll-runs/{id}", h.deleteRun)
		r.With(auth.Require("payroll", "view")).Get("/api/v1/payroll-runs/{id}/review", h.reviewRun)
		r.With(auth.Require("payroll", "view")).Get("/api/v1/payroll-runs/{id}/payslips", h.payslipsZip)
		r.With(auth.Require("payroll", "view")).Get("/api/v1/payroll-runs/{id}/extra-lines", h.listExtraLines)
		r.With(auth.Require("tax_withholders", "view")).Get("/api/v1/tax-withholders", h.listWithholders)
		r.With(auth.Require("tax_withholders", "edit")).Post("/api/v1/tax-withholders", h.saveWithholder)
		r.With(auth.Require("tax_withholders", "edit")).Put("/api/v1/tax-withholders/{id}", h.saveWithholder)
		r.With(auth.Require("tax_withholders", "edit")).Delete("/api/v1/tax-withholders/{id}", h.deleteWithholder)
		r.With(auth.Require("payroll", "edit")).Put("/api/v1/payroll-runs/{id}/extra-lines", h.setExtraLines)
		r.With(auth.Require("payroll", "edit")).Post("/api/v1/payroll-runs/{id}/leave-encashment", h.leaveEncashment)
		r.With(auth.Require("payroll", "approve")).Post("/api/v1/payroll-runs/{id}/finalize", h.finalize)
		r.With(auth.Require("payroll", "approve")).Post("/api/v1/payroll-runs/{id}/post-to-ias", h.postToIAS)
		r.With(auth.Require("payroll", "approve")).Post("/api/v1/payroll-runs/{id}/cancel", h.cancelRun)
		r.With(auth.Require("payroll", "approve")).Post("/api/v1/payroll-runs/{id}/retry-reversal", h.retryReversal)
		r.With(auth.Require("payroll", "view")).Post("/api/v1/payroll-runs/{id}/refresh-ias", h.refreshIAS)
		// Ekspor transfer bank run final (JSON pratinjau; format=csv|xlsx berkas siap unggah ke bank).
		r.With(auth.Require("payroll", "view")).Get("/api/v1/payroll-runs/{id}/bank-transfer", h.bankTransfer)
		// Kas kecil (petty cash).
		r.With(auth.Require("payroll", "view")).Get("/api/v1/honorarium", h.listHonorarium)
		r.With(auth.Require("payroll", "create")).Post("/api/v1/honorarium", h.createHonorarium)
		r.With(auth.Require("payroll", "edit")).Delete("/api/v1/honorarium/{id}", h.deleteHonorarium)
		r.With(auth.Require("payroll", "view")).Get("/api/v1/honorarium/{id}/pdf", h.honorariumPDF)
		r.With(auth.Require("payroll", "approve")).Post("/api/v1/honorarium/{id}/post-to-ias", h.honorariumToIAS)
		r.With(auth.Require("petty_cash", "view")).Get("/api/v1/petty-cash/accounts", h.listPettyCashAccounts)
		r.With(auth.Require("petty_cash", "create")).Post("/api/v1/petty-cash/accounts", h.createPettyCashAccount)
		r.With(auth.Require("petty_cash", "view")).Get("/api/v1/petty-cash/transactions", h.listPettyCashTxns)
		r.With(auth.Require("petty_cash", "create")).Post("/api/v1/petty-cash/accounts/{id}/transactions", h.createPettyCashTxn)
		r.With(auth.Require("petty_cash", "approve")).Post("/api/v1/petty-cash/transactions/{id}/post-to-ias", h.pettyCashToIAS)
		// Mapping akun IAS
		r.With(auth.Require("ias", "view")).Get("/api/v1/integration/ias/mapping", h.getMapping)
		r.With(auth.Require("ias", "edit")).Put("/api/v1/integration/ias/mapping", h.setMapping)
		// Parameter iuran BPJS
		r.With(auth.Require("payroll", "view")).Get("/api/v1/payroll/bpjs-settings", h.getBPJSSettings)
		r.With(auth.Require("payroll", "edit")).Put("/api/v1/payroll/bpjs-settings", h.setBPJSSettings)
		r.With(auth.Require("payroll", "view")).Get("/api/v1/payroll/payslip-layout", h.getPayslipLayout)
		r.With(auth.Require("payroll", "edit")).Put("/api/v1/payroll/payslip-layout", h.setPayslipLayout)
		// Slip gaji admin
		r.With(auth.Require("payroll", "view")).Get("/api/v1/payslips/{id}", h.payslip(false))
		r.With(auth.Require("payroll", "view")).Get("/api/v1/payslips/{id}/pdf", h.payslipPDF(false))
		// ESS mobile: cukup login, service membatasi ke slip milik sendiri
		r.Get("/api/mobile/v1/me/payslips", h.myPayslips)
		r.Get("/api/mobile/v1/me/payslips/{id}", h.payslip(true))
		r.Get("/api/mobile/v1/me/payslips/{id}/pdf", h.payslipPDF(true))
		// Reimbursement (web)
		r.With(auth.Require("reimbursements", "view")).Get("/api/v1/reimbursements", h.listReimbursements)
		r.With(auth.Require("reimbursements", "create")).Post("/api/v1/reimbursements", h.createReimbursement)
		r.Get("/api/v1/reimbursements/{id}/attachments", h.reimbursementAttachments)
		r.Post("/api/v1/reimbursements/{id}/approve", h.reviewReimbursement(true))
		r.Post("/api/v1/reimbursements/{id}/reject", h.reviewReimbursement(false))
		// Reimbursement ESS mobile: cukup login, dibatasi ke karyawan sendiri
		r.Get("/api/mobile/v1/me/reimbursements", h.myReimbursements)
		r.Post("/api/mobile/v1/me/reimbursements", h.createMyReimbursement)
		r.Post("/api/mobile/v1/me/reimbursements/{id}/cancel", h.cancelMy(h.svc.CancelMyReimbursement))
		// Lembur & kasbon ESS: karyawan dari token, tanpa izin payroll:create
		r.Get("/api/mobile/v1/me/overtime-requests", h.myOvertime)
		r.Post("/api/mobile/v1/me/overtime-requests", h.createMyOvertime)
		r.Post("/api/mobile/v1/me/overtime-requests/{id}/cancel", h.cancelMy(h.svc.CancelMyOvertime))
		r.Get("/api/mobile/v1/me/overtime-estimate", h.myOvertimeEstimate)
		r.Get("/api/mobile/v1/me/cash-advances", h.myAdvances)
		r.Post("/api/mobile/v1/me/cash-advances", h.createMyAdvance)
		r.Post("/api/mobile/v1/me/cash-advances/{id}/cancel", h.cancelMy(h.svc.CancelMyAdvance))
		r.Get("/api/mobile/v1/me/cash-advance-estimate", h.myAdvanceEstimate)
		r.Get("/api/mobile/v1/me/a1", h.myA1)
		r.Get("/api/mobile/v1/me/a1/{year}/pdf", h.myA1PDF)
		// Laporan payroll + ekspor CSV
		r.With(auth.Require("reports", "view")).Get("/api/v1/payroll-reports/{report}", h.report)
		// Bukti potong 1721-A1
		r.With(auth.Require("reports", "view")).Get("/api/v1/payroll-a1", h.listA1)
		r.With(auth.Require("reports", "approve")).Post("/api/v1/payroll-a1/issue", h.issueA1)
		r.With(auth.Require("reports", "view")).Get("/api/v1/payroll-a1/pdf", h.a1PDF)
		r.With(auth.Require("reports", "view")).Get("/api/v1/payroll-a1/csv", h.a1CSV)
	})
}

func writeErr(w http.ResponseWriter, err error) {
	var ie *InputError
	var apiErr *ias.APIError
	switch {
	case approval.WriteError(w, err):
	case errors.As(err, &ie):
		httpx.Error(w, http.StatusBadRequest, "HR-PAY-001", "Input tidak valid.", map[string]any{"fields": ie.Fields})
	case errors.Is(err, employee.ErrNotLinked):
		httpx.Error(w, http.StatusForbidden, "HR-EMP-004", "Akun Anda belum tertaut ke data karyawan. Hubungi admin HR.", nil)
	case errors.Is(err, ErrNotFound), errors.Is(err, employee.ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "HR-PAY-002", "Data tidak ditemukan.", nil)
	case errors.Is(err, ErrConflict):
		httpx.Error(w, http.StatusConflict, "HR-PAY-003", "Data sudah ada.", nil)
	case errors.Is(err, ErrInvalidState):
		httpx.Error(w, http.StatusConflict, "HR-PAY-004", "Status data tidak mengizinkan aksi ini.", nil)
	case errors.Is(err, ErrMapping):
		httpx.Error(w, http.StatusUnprocessableEntity, "HR-PAY-005", "Mapping akun IAS belum lengkap: "+err.Error(), nil)
	case errors.Is(err, ErrReimbNotFound):
		httpx.Error(w, http.StatusNotFound, "HR-PAY-006", "Reimbursement tidak ditemukan.", nil)
	case errors.Is(err, ErrReimbNotPend):
		httpx.Error(w, http.StatusConflict, "HR-PAY-007", "Reimbursement sudah diproses.", nil)
	case errors.Is(err, ErrA1NotIssued):
		httpx.Error(w, http.StatusConflict, "HR-PAY-008", "Nomor bukti potong A1 belum diterbitkan. Klik Terbitkan nomor A1 terlebih dahulu.", nil)
	case errors.Is(err, ErrInsufficientBalance):
		httpx.Error(w, http.StatusUnprocessableEntity, "HR-PAY-009", "Saldo kas kecil tidak cukup untuk pengeluaran ini.", nil)
	case errors.Is(err, ErrNotConfigured), errors.Is(err, ias.ErrNotConfigured):
		httpx.Error(w, http.StatusServiceUnavailable, "HR-IAS-001", "Kredensial IAS belum diatur di server.", nil)
	case errors.As(err, &apiErr):
		slog.Warn("ias journal", "status", apiErr.Status, "body", apiErr.Body)
		httpx.Error(w, http.StatusFailedDependency, "HR-IAS-002", "IAS menolak permintaan jurnal: "+apiErr.Body, nil)
	default:
		slog.Error("payroll", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
	}
}

func idParam(r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	return id, err == nil
}

func (h *Handler) listComponents(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.ListComponents(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createComponent(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in ComponentInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.CreateComponent(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, item)
}

func (h *Handler) getSalary(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := idParam(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id karyawan tidak valid.", nil)
		return
	}
	items, err := h.svc.GetSalary(r.Context(), p.CompanyID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	family, err := h.svc.GetBPJSFamily(r.Context(), p.CompanyID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items, "bpjs_family_extra": family})
}

func (h *Handler) setSalary(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := idParam(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id karyawan tidak valid.", nil)
		return
	}
	var in struct {
		Items           []SalaryItemInput `json:"items"`
		BPJSFamilyExtra *int              `json:"bpjs_family_extra"` // opsional; nil = tidak diubah
	}
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	if in.BPJSFamilyExtra != nil {
		if err := h.svc.SetBPJSFamily(r.Context(), p.CompanyID, p.AccountID, id, *in.BPJSFamilyExtra); err != nil {
			writeErr(w, err)
			return
		}
	}
	items, err := h.svc.SetSalary(r.Context(), p.CompanyID, p.AccountID, id, in.Items)
	if err != nil {
		writeErr(w, err)
		return
	}
	family, err := h.svc.GetBPJSFamily(r.Context(), p.CompanyID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items, "bpjs_family_extra": family})
}

func (h *Handler) listOvertime(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.ListOvertime(r.Context(), p.CompanyID, strings.TrimSpace(r.URL.Query().Get("status")))
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createOvertime(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in OvertimeInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.CreateOvertime(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, item)
}

func (h *Handler) reviewOvertime(approve bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := auth.From(r.Context())
		id, ok := idParam(r)
		if !ok {
			httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id lembur tidak valid.", nil)
			return
		}
		item, err := h.svc.ReviewOvertime(r.Context(), p.CompanyID, id, approval.ActorFrom(p, "overtime"), approve)
		if err != nil {
			writeErr(w, err)
			return
		}
		httpx.JSON(w, http.StatusOK, item)
	}
}

func (h *Handler) listAdvances(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.ListAdvances(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createAdvance(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in CashAdvanceInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.CreateAdvance(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, item)
}

func (h *Handler) listRuns(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.ListRuns(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createRun(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in RunInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.CreateRun(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, item)
}

func (h *Handler) getRun(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := idParam(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id run tidak valid.", nil)
		return
	}
	d, err := h.svc.GetRun(r.Context(), p.CompanyID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, d)
}

func (h *Handler) calculate(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := idParam(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id run tidak valid.", nil)
		return
	}
	d, err := h.svc.Calculate(r.Context(), p.CompanyID, p.AccountID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, d)
}

func (h *Handler) finalize(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := idParam(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id run tidak valid.", nil)
		return
	}
	d, err := h.svc.Finalize(r.Context(), p.CompanyID, p.AccountID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, d)
}

func (h *Handler) postToIAS(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := idParam(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id run tidak valid.", nil)
		return
	}
	run, err := h.svc.PostToIAS(r.Context(), p.CompanyID, p.AccountID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, run)
}

func (h *Handler) refreshIAS(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := idParam(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id run tidak valid.", nil)
		return
	}
	run, err := h.svc.RefreshIASStatus(r.Context(), p.CompanyID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, run)
}

func (h *Handler) getMapping(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	m, err := h.svc.GetMapping(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, m)
}

func (h *Handler) setMapping(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in map[string]string
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	m, err := h.svc.SetMapping(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, m)
}

func (h *Handler) getBPJSSettings(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	out, err := h.svc.GetBPJSSettings(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) setBPJSSettings(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in BPJSSettings
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	out, err := h.svc.SetBPJSSettings(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) myPayslips(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.ListMyPayslips(r.Context(), p.CompanyID, p.AccountID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) payslip(own bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := auth.From(r.Context())
		id, ok := idParam(r)
		if !ok {
			httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id slip tidak valid.", nil)
			return
		}
		var it Item
		var err error
		if own {
			it, err = h.svc.MyPayslip(r.Context(), p.CompanyID, p.AccountID, id)
		} else {
			it, err = h.svc.GetPayslip(r.Context(), p.CompanyID, id)
		}
		if err != nil {
			writeErr(w, err)
			return
		}
		httpx.JSON(w, http.StatusOK, it)
	}
}

func (h *Handler) payslipPDF(own bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := auth.From(r.Context())
		id, ok := idParam(r)
		if !ok {
			httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id slip tidak valid.", nil)
			return
		}
		if own {
			if _, err := h.svc.MyPayslip(r.Context(), p.CompanyID, p.AccountID, id); err != nil {
				writeErr(w, err)
				return
			}
		}
		data, name, err := h.svc.PayslipPDF(r.Context(), p.CompanyID, id)
		if err != nil {
			writeErr(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
	}
}

func (h *Handler) cancelRun(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := idParam(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id run tidak valid.", nil)
		return
	}
	var in CancelInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	res, err := h.svc.CancelRun(r.Context(), p.CompanyID, p.AccountID, id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, res)
}

func (h *Handler) retryReversal(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := idParam(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id run tidak valid.", nil)
		return
	}
	run, err := h.svc.RetryReversal(r.Context(), p.CompanyID, p.AccountID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, run)
}

func (h *Handler) getPayslipLayout(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	l, err := h.svc.GetPayslipLayout(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, l)
}

func (h *Handler) setPayslipLayout(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in PayslipLayout
	if err := httpx.DecodeLarge(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid (gambar maks 300 KB).", nil)
		return
	}
	l, err := h.svc.SetPayslipLayout(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, l)
}

// listHonorarium: ?year=YYYY (default tahun ini) &format=csv|xlsx untuk ekspor.
func (h *Handler) listHonorarium(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	q := r.URL.Query()
	year := q.Get("year")
	if len(year) != 4 {
		year = clock.Now().In(clock.Jakarta()).Format("2006")
	}
	items, err := h.svc.ListHonorarium(r.Context(), p.CompanyID, year)
	if err != nil {
		writeErr(w, err)
		return
	}
	if f := q.Get("format"); f == "csv" || f == "xlsx" {
		rows := make([][]string, 0, len(items))
		for _, it := range items {
			rows = append(rows, []string{it.PaymentDate, it.PayeeName, it.PayeeNIK, it.PayeeNPWP, it.Description,
				int64s(it.Gross), int64s(it.DPP), int64s(it.PPh21), int64s(it.Net)})
		}
		writeTable(w, f, "honorarium-"+year+".csv", []string{"tanggal", "nama", "nik", "npwp", "keterangan", "bruto", "dpp", "pph21", "dibayar"}, rows)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"year": year, "items": items})
}

func (h *Handler) createHonorarium(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in HonorariumInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.CreateHonorarium(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, item)
}

func (h *Handler) deleteHonorarium(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := idParam(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id tidak valid.", nil)
		return
	}
	if err := h.svc.DeleteHonorarium(r.Context(), p.CompanyID, p.AccountID, id); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) honorariumPDF(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := idParam(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id tidak valid.", nil)
		return
	}
	data, name, err := h.svc.HonorariumPDF(r.Context(), p.CompanyID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	_, _ = w.Write(data)
}

func (h *Handler) honorariumToIAS(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := idParam(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id tidak valid.", nil)
		return
	}
	item, err := h.svc.PostHonorariumToIAS(r.Context(), p.CompanyID, p.AccountID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, item)
}
