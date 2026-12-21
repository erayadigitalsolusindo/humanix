package recruitment

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"eraya-hr/backend/internal/auth"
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
		r.With(auth.Require("recruitment", "view")).Get("/api/v1/recruitment/vacancies", h.listVacancies)
		r.With(auth.Require("recruitment", "create")).Post("/api/v1/recruitment/vacancies", h.createVacancy)
		r.With(auth.Require("recruitment", "edit")).Put("/api/v1/recruitment/vacancies/{id}", h.updateVacancy)
		r.With(auth.Require("recruitment", "delete")).Delete("/api/v1/recruitment/vacancies/{id}", h.deleteVacancy)
		r.With(auth.Require("recruitment", "view")).Get("/api/v1/recruitment/applicants", h.listApplicants)
		r.With(auth.Require("recruitment", "create")).Post("/api/v1/recruitment/applicants", h.createApplicant)
		r.With(auth.Require("recruitment", "edit")).Put("/api/v1/recruitment/applicants/{id}", h.updateApplicant)
		r.With(auth.Require("recruitment", "delete")).Delete("/api/v1/recruitment/applicants/{id}", h.deleteApplicant)
		r.With(auth.Require("recruitment", "create")).Post("/api/v1/recruitment/applicants/{id}/hire", h.hire)
	})
}

func writeErr(w http.ResponseWriter, err error) {
	var ie *InputError
	switch {
	case errors.As(err, &ie):
		httpx.Error(w, http.StatusBadRequest, "HR-RCT-001", "Input tidak valid.", map[string]any{"fields": ie.Fields})
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "HR-RCT-002", "Lowongan tidak ditemukan.", nil)
	case errors.Is(err, ErrApplicantNotFound):
		httpx.Error(w, http.StatusNotFound, "HR-RCT-003", "Pelamar tidak ditemukan.", nil)
	case errors.Is(err, ErrConflict):
		httpx.Error(w, http.StatusConflict, "HR-RCT-004", "Email pelamar atau nomor karyawan sudah dipakai.", nil)
	case errors.Is(err, ErrClosed):
		httpx.Error(w, http.StatusConflict, "HR-RCT-005", "Lowongan tidak menerima pelamar baru. Buka lowongan dulu.", nil)
	case errors.Is(err, ErrInUse):
		httpx.Error(w, http.StatusConflict, "HR-RCT-006", "Lowongan masih punya pelamar. Tutup saja bila tidak dipakai lagi.", nil)
	case errors.Is(err, ErrHired):
		httpx.Error(w, http.StatusConflict, "HR-RCT-007", "Pelamar sudah menjadi karyawan.", nil)
	default:
		slog.Error("recruitment", "err", err)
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

func (h *Handler) listVacancies(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.ListVacancies(r.Context(), p.CompanyID, r.URL.Query().Get("status"), r.URL.Query().Get("search"))
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createVacancy(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in VacancyInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	v, err := h.svc.CreateVacancy(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, v)
}

func (h *Handler) updateVacancy(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := idParam(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id lowongan tidak valid.", nil)
		return
	}
	var in VacancyInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	v, err := h.svc.UpdateVacancy(r.Context(), p.CompanyID, p.AccountID, id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, v)
}

func (h *Handler) deleteVacancy(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := idParam(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id lowongan tidak valid.", nil)
		return
	}
	if err := h.svc.DeleteVacancy(r.Context(), p.CompanyID, p.AccountID, id); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listApplicants(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	vacancyID, ok := queryUUID(r, "vacancy_id")
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "vacancy_id tidak valid.", nil)
		return
	}
	items, err := h.svc.ListApplicants(r.Context(), p.CompanyID, vacancyID, r.URL.Query().Get("stage"), r.URL.Query().Get("search"))
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createApplicant(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in ApplicantInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	a, err := h.svc.CreateApplicant(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, a)
}

func (h *Handler) updateApplicant(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := idParam(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id pelamar tidak valid.", nil)
		return
	}
	var in ApplicantInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	a, err := h.svc.UpdateApplicant(r.Context(), p.CompanyID, p.AccountID, id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, a)
}

func (h *Handler) deleteApplicant(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := idParam(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id pelamar tidak valid.", nil)
		return
	}
	if err := h.svc.DeleteApplicant(r.Context(), p.CompanyID, p.AccountID, id); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) hire(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := idParam(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id pelamar tidak valid.", nil)
		return
	}
	var in HireInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	a, err := h.svc.Hire(r.Context(), p.CompanyID, p.AccountID, id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, a)
}
