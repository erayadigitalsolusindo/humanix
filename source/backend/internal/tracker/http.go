package tracker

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
		// Daftar klien dipakai pemilih time tracker (mobile karyawan), jadi cukup attendance:view.
		r.With(auth.Require("attendance", "view")).Get("/api/v1/clients", h.listClients)
		r.With(auth.Require("tasks", "edit")).Post("/api/v1/clients", h.createClient)
		r.With(auth.Require("tasks", "view")).Get("/api/v1/tasks", h.listTasks)
		r.With(auth.Require("tasks", "edit")).Post("/api/v1/tasks", h.createTask)
		r.With(auth.Require("tasks", "edit")).Put("/api/v1/tasks/{id}", h.updateTask)
		// ESS "Tugas saya": cukup login; karyawan dari token.
		r.Get("/api/mobile/v1/me/tasks", h.myTasks)
		r.Put("/api/mobile/v1/me/tasks/{id}/status", h.setMyTaskStatus)
	})
}

// me: karyawan milik akun login; false = respons galat sudah ditulis.
func (h *Handler) me(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, uuid.UUID, bool) {
	p, _ := auth.From(r.Context())
	ref, err := h.emp.ResolveForAccount(r.Context(), p.CompanyID, p.AccountID)
	if errors.Is(err, employee.ErrNotLinked) {
		httpx.Error(w, http.StatusForbidden, "HR-EMP-004", "Akun Anda belum tertaut ke data karyawan. Hubungi admin HR.", nil)
		return uuid.Nil, uuid.Nil, uuid.Nil, false
	}
	if err != nil {
		writeErr(w, err)
		return uuid.Nil, uuid.Nil, uuid.Nil, false
	}
	return p.CompanyID, p.AccountID, ref.ID, true
}

func (h *Handler) myTasks(w http.ResponseWriter, r *http.Request) {
	co, _, emp, ok := h.me(w, r)
	if !ok {
		return
	}
	items, err := h.svc.ListMyTasks(r.Context(), co, emp, strings.TrimSpace(r.URL.Query().Get("status")))
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) setMyTaskStatus(w http.ResponseWriter, r *http.Request) {
	co, acc, emp, ok := h.me(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id tidak valid.", nil)
		return
	}
	var in struct {
		Status string `json:"status"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	t, err := h.svc.SetMyTaskStatus(r.Context(), co, acc, emp, id, in.Status)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, t)
}

func writeErr(w http.ResponseWriter, err error) {
	var ie *InputError
	switch {
	case errors.As(err, &ie):
		httpx.Error(w, http.StatusBadRequest, "HR-TRK-001", "Input tidak valid.", map[string]any{"fields": ie.Fields})
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "HR-TRK-002", "Data tidak ditemukan.", nil)
	case errors.Is(err, ErrConflict):
		httpx.Error(w, http.StatusConflict, "HR-TRK-003", "Nama klien sudah ada.", nil)
	default:
		slog.Error("tracker", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
	}
}

func (h *Handler) listClients(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.ListClients(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createClient(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in ClientInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.CreateClient(r.Context(), p.CompanyID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, item)
}

func (h *Handler) listTasks(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.ListTasks(r.Context(), p.CompanyID, strings.TrimSpace(r.URL.Query().Get("status")))
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createTask(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in TaskInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.CreateTask(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, item)
}

func (h *Handler) updateTask(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id tugas tidak valid.", nil)
		return
	}
	var in TaskInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.UpdateTask(r.Context(), p.CompanyID, id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, item)
}
