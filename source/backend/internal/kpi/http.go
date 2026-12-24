package kpi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/employee"
	"eraya-hr/backend/internal/platform/httpx"
)

// EmployeeResolver: karyawan milik akun login (ESS /me).
type EmployeeResolver interface {
	ResolveForAccount(ctx context.Context, companyID, accountID uuid.UUID) (employee.EmployeeRef, error)
}

type Handler struct {
	svc  *Service
	auth *auth.Service
	emp  EmployeeResolver
}

func NewHandler(svc *Service, authSvc *auth.Service, emp EmployeeResolver) *Handler {
	return &Handler{svc: svc, auth: authSvc, emp: emp}
}

func (h *Handler) Routes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(h.auth.Authenticate)
		r.With(auth.Require("kpi", "view")).Get("/api/v1/kpi/indicators", h.listIndicators)
		r.With(auth.Require("kpi", "edit")).Post("/api/v1/kpi/indicators", h.createIndicator)
		r.With(auth.Require("kpi", "edit")).Put("/api/v1/kpi/indicators/{id}", h.updateIndicator)
		r.With(auth.Require("kpi", "delete")).Delete("/api/v1/kpi/indicators/{id}", h.deleteIndicator)
		r.With(auth.Require("kpi", "view")).Get("/api/v1/kpi/summary", h.monitor)
		r.With(auth.Require("kpi", "edit")).Get("/api/v1/kpi/form", h.form)
		r.With(auth.Require("kpi", "view")).Get("/api/v1/kpi/evaluations", h.listEvaluations)
		r.With(auth.Require("kpi", "edit")).Post("/api/v1/kpi/evaluations", h.createEvaluation)
		r.With(auth.Require("kpi", "view")).Get("/api/v1/kpi/evaluations/{id}", h.getEvaluation)
		r.With(auth.Require("kpi", "edit")).Put("/api/v1/kpi/evaluations/{id}", h.updateEvaluation)
		r.With(auth.Require("kpi", "delete")).Delete("/api/v1/kpi/evaluations/{id}", h.deleteEvaluation)
		// ESS "KPI saya": cukup login; karyawan dari token.
		r.Get("/api/mobile/v1/me/kpi", h.myEvaluations)
	})
}

func (h *Handler) myEvaluations(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	ref, err := h.emp.ResolveForAccount(r.Context(), p.CompanyID, p.AccountID)
	if errors.Is(err, employee.ErrNotLinked) {
		httpx.Error(w, http.StatusForbidden, "HR-EMP-004", "Akun Anda belum tertaut ke data karyawan. Hubungi admin HR.", nil)
		return
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	items, err := h.svc.MyEvaluations(r.Context(), p.CompanyID, ref.ID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func writeErr(w http.ResponseWriter, err error) {
	var ie *InputError
	switch {
	case errors.As(err, &ie):
		httpx.Error(w, http.StatusBadRequest, "HR-KPI-001", "Input tidak valid.", map[string]any{"fields": ie.Fields})
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "HR-KPI-002", "Indikator KPI tidak ditemukan.", nil)
	case errors.Is(err, ErrConflict):
		httpx.Error(w, http.StatusConflict, "HR-KPI-003", "Kode indikator sudah dipakai.", nil)
	case errors.Is(err, ErrInUse):
		httpx.Error(w, http.StatusConflict, "HR-KPI-004", "Indikator masih dipakai penilaian. Nonaktifkan saja bila tidak dipakai lagi.", nil)
	case errors.Is(err, ErrEvalNotFound):
		httpx.Error(w, http.StatusNotFound, "HR-KPI-005", "Penilaian KPI tidak ditemukan.", nil)
	case errors.Is(err, ErrEvalConflict):
		httpx.Error(w, http.StatusConflict, "HR-KPI-006", "Karyawan sudah punya penilaian untuk periode ini.", nil)
	case errors.Is(err, ErrEmployeeNotFound):
		httpx.Error(w, http.StatusNotFound, "HR-KPI-007", "Karyawan tidak ditemukan.", nil)
	default:
		slog.Error("kpi", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
	}
}

func idParam(r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	return id, err == nil
}

func queryUUID(r *http.Request, key string) (*uuid.UUID, bool) {
	raw := strings.TrimSpace(r.URL.Query().Get(key))
	if raw == "" {
		return nil, true
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return nil, false
	}
	return &id, true
}

func (h *Handler) listIndicators(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.ListIndicators(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createIndicator(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in IndicatorInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	x, err := h.svc.CreateIndicator(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, x)
}

func (h *Handler) updateIndicator(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := idParam(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id indikator tidak valid.", nil)
		return
	}
	var in IndicatorInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	x, err := h.svc.UpdateIndicator(r.Context(), p.CompanyID, p.AccountID, id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, x)
}

func (h *Handler) deleteIndicator(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := idParam(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id indikator tidak valid.", nil)
		return
	}
	if err := h.svc.DeleteIndicator(r.Context(), p.CompanyID, p.AccountID, id); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listEvaluations(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	employeeID, ok := queryUUID(r, "employee_id")
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "employee_id tidak valid.", nil)
		return
	}
	items, err := h.svc.ListEvaluations(r.Context(), p.CompanyID, employeeID, r.URL.Query().Get("period"))
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createEvaluation(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in EvaluationInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	ev, err := h.svc.CreateEvaluation(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, ev)
}

func (h *Handler) getEvaluation(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := idParam(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id penilaian tidak valid.", nil)
		return
	}
	ev, err := h.svc.GetEvaluation(r.Context(), p.CompanyID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, ev)
}

func (h *Handler) updateEvaluation(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := idParam(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id penilaian tidak valid.", nil)
		return
	}
	var in EvaluationInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	ev, err := h.svc.UpdateEvaluation(r.Context(), p.CompanyID, p.AccountID, id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, ev)
}

func (h *Handler) deleteEvaluation(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := idParam(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id penilaian tidak valid.", nil)
		return
	}
	if err := h.svc.DeleteEvaluation(r.Context(), p.CompanyID, p.AccountID, id); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
