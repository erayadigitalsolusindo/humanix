package leave

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"eraya-hr/backend/internal/approval"
	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/employee"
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
		r.With(auth.Require("leave", "view")).Get("/api/v1/leave-types", h.listTypes)
		r.With(auth.Require("leave", "edit")).Post("/api/v1/leave-types", h.createType)
		r.With(auth.Require("leave", "edit")).Put("/api/v1/leave-types/{id}/carry-over", h.setCarryOver)
		r.With(auth.Require("leave", "edit")).Get("/api/v1/leave-adjustments", h.listAdjustments)
		r.With(auth.Require("leave", "edit")).Post("/api/v1/leave-adjustments", h.createAdjustment)
		r.With(auth.Require("leave", "edit")).Post("/api/v1/leave-carry-over", h.carryOver)
		r.With(auth.Require("leave", "view")).Get("/api/v1/leave-requests", h.listRequests)
		r.With(auth.Require("leave", "create")).Post("/api/v1/leave-requests", h.createRequest)
		// Izin dicek di service: penyetuju tahap alur, atau leave:approve bila tanpa alur.
		r.Post("/api/v1/leave-requests/{id}/approve", h.review(true))
		r.Post("/api/v1/leave-requests/{id}/reject", h.review(false))
		r.With(auth.Require("leave", "view")).Get("/api/v1/leave-balances", h.balances)
		r.With(auth.Require("leave", "view")).Get("/api/mobile/v1/me/leave-balances", h.myBalances)
		r.Post("/api/mobile/v1/me/leave-requests/{id}/cancel", h.cancelMine)
	})
}

func writeErr(w http.ResponseWriter, err error) {
	var ie *InputError
	switch {
	case approval.WriteError(w, err):
	case errors.As(err, &ie):
		httpx.Error(w, http.StatusBadRequest, "HR-LEV-001", "Input tidak valid.", map[string]any{"fields": ie.Fields})
	case errors.Is(err, employee.ErrNotLinked):
		httpx.Error(w, http.StatusForbidden, "HR-EMP-004", "Akun Anda belum tertaut ke data karyawan. Hubungi admin HR.", nil)
	case errors.Is(err, employee.ErrNotFound), errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "HR-LEV-002", "Data tidak ditemukan.", nil)
	case errors.Is(err, ErrTypeNotFound):
		httpx.Error(w, http.StatusBadRequest, "HR-LEV-003", "Jenis cuti tidak ditemukan.", nil)
	case errors.Is(err, ErrConflict):
		httpx.Error(w, http.StatusConflict, "HR-LEV-004", "Kode jenis cuti sudah dipakai.", nil)
	case errors.Is(err, ErrOverlap):
		httpx.Error(w, http.StatusConflict, "HR-LEV-005", "Tanggal bentrok dengan pengajuan cuti lain.", nil)
	case errors.Is(err, ErrInsufficientQuota):
		httpx.Error(w, http.StatusConflict, "HR-LEV-006", "Saldo cuti tidak cukup.", nil)
	case errors.Is(err, ErrNotPending):
		httpx.Error(w, http.StatusConflict, "HR-LEV-007", "Pengajuan sudah diproses.", nil)
	default:
		slog.Error("leave", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
	}
}

func (h *Handler) listTypes(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.ListTypes(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createType(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in LeaveTypeInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.CreateType(r.Context(), p.CompanyID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, item)
}

func (h *Handler) listRequests(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	all := p.Can("leave", "approve")
	items, err := h.svc.ListRequests(r.Context(), p.CompanyID, p.AccountID, all, strings.TrimSpace(r.URL.Query().Get("status")))
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createRequest(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in RequestInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	if in.EmployeeID != nil && !p.Can("leave", "approve") && !p.Can("leave", "edit") {
		httpx.Error(w, http.StatusForbidden, "HR-AUTH-004", "Anda tidak boleh mengajukan cuti untuk karyawan lain.", nil)
		return
	}
	item, err := h.svc.CreateRequest(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, item)
}

type reviewInput struct {
	Note string `json:"note"`
}

func (h *Handler) review(approve bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := auth.From(r.Context())
		id, err := uuid.Parse(chi.URLParam(r, "id"))
		if err != nil {
			httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id pengajuan tidak valid.", nil)
			return
		}
		var in reviewInput
		_ = httpx.Decode(r, &in) // body opsional
		item, err := h.svc.Review(r.Context(), p.CompanyID, id, approval.ActorFrom(p, "leave"), approve, in.Note)
		if err != nil {
			writeErr(w, err)
			return
		}
		httpx.JSON(w, http.StatusOK, item)
	}
}

func (h *Handler) balances(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var employeeID uuid.UUID
	if raw := strings.TrimSpace(r.URL.Query().Get("employee_id")); raw != "" {
		if !p.Can("leave", "approve") && !p.Can("leave", "edit") {
			httpx.Error(w, http.StatusForbidden, "HR-AUTH-004", "Anda tidak boleh melihat saldo cuti karyawan lain.", nil)
			return
		}
		id, err := uuid.Parse(raw)
		if err != nil {
			httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "employee_id tidak valid.", nil)
			return
		}
		employeeID = id
	} else {
		ref, err := h.svc.emp.ResolveForAccount(r.Context(), p.CompanyID, p.AccountID)
		if err != nil {
			writeErr(w, err)
			return
		}
		employeeID = ref.ID
	}
	year := 0
	if raw := strings.TrimSpace(r.URL.Query().Get("year")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			year = n
		}
	}
	items, err := h.svc.Balances(r.Context(), p.CompanyID, employeeID, year)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) myBalances(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.BalancesForAccount(r.Context(), p.CompanyID, p.AccountID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) cancelMine(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id pengajuan tidak valid.", nil)
		return
	}
	item, err := h.svc.CancelMine(r.Context(), p.CompanyID, p.AccountID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, item)
}

func (h *Handler) setCarryOver(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id jenis cuti tidak valid.", nil)
		return
	}
	var in CarryOverRule
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	t, err := h.svc.SetCarryOverRule(r.Context(), p.CompanyID, p.AccountID, id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, t)
}

func (h *Handler) listAdjustments(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	q := r.URL.Query()
	var empID *uuid.UUID
	if raw := strings.TrimSpace(q.Get("employee_id")); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "employee_id tidak valid.", nil)
			return
		}
		empID = &id
	}
	year, _ := strconv.Atoi(q.Get("year"))
	items, err := h.svc.ListAdjustments(r.Context(), p.CompanyID, empID, year)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createAdjustment(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in AdjustmentInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	a, err := h.svc.CreateAdjustment(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, a)
}

func (h *Handler) carryOver(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in struct {
		Year int `json:"year"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	n, err := h.svc.ProcessCarryOver(r.Context(), p.CompanyID, &p.AccountID, in.Year)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"from_year": in.Year, "to_year": in.Year + 1, "rows": n})
}
