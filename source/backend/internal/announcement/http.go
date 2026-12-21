package announcement

import (
	"errors"
	"log/slog"
	"net/http"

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
		r.Get("/api/mobile/v1/me/announcements", h.list(true))
		r.With(auth.Require("announcements", "view")).Get("/api/v1/announcements", h.list(false))
		r.With(auth.Require("announcements", "edit")).Post("/api/v1/announcements", h.create)
		r.With(auth.Require("announcements", "edit")).Put("/api/v1/announcements/{id}", h.update)
		r.With(auth.Require("announcements", "edit")).Delete("/api/v1/announcements/{id}", h.delete)
	})
}

func writeErr(w http.ResponseWriter, err error) {
	var ie *InputError
	switch {
	case errors.As(err, &ie):
		httpx.Error(w, http.StatusBadRequest, "HR-ANN-001", "Input tidak valid.", map[string]any{"fields": ie.Fields})
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "HR-ANN-002", "Pengumuman tidak ditemukan.", nil)
	default:
		slog.Error("announcement", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
	}
}

func (h *Handler) list(activeOnly bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := auth.From(r.Context())
		items, err := h.svc.List(r.Context(), p.CompanyID, activeOnly)
		if err != nil {
			writeErr(w, err)
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in Input
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	a, err := h.svc.Create(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, a)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id pengumuman tidak valid.", nil)
		return
	}
	var in Input
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	a, err := h.svc.Update(r.Context(), p.CompanyID, p.AccountID, id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, a)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id pengumuman tidak valid.", nil)
		return
	}
	if err := h.svc.Delete(r.Context(), p.CompanyID, p.AccountID, id); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
