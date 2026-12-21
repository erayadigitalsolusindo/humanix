package approval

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
		r.Get("/api/v1/approvals/inbox", h.inbox)
		r.Get("/api/v1/approvals/accounts", h.accounts)
		r.Get("/api/v1/approvals/{type}/{id}", h.steps)
		r.With(auth.Require("settings", "view")).Get("/api/v1/approval-flows", h.listFlows)
		r.With(auth.Require("settings", "edit")).Put("/api/v1/approval-flows", h.setFlow)
		r.Get("/api/v1/approval-delegations", h.listDelegations)
		r.Post("/api/v1/approval-delegations", h.createDelegation)
		r.Delete("/api/v1/approval-delegations/{id}", h.deleteDelegation)
	})
}

// WriteError menulis galat approval dan mengembalikan true; dipakai writeErr modul cuti/presensi/payroll.
func WriteError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, ErrForbidden):
		httpx.Error(w, http.StatusForbidden, "HR-APR-003", "Anda bukan penyetuju tahap approval ini.", nil)
	case errors.Is(err, ErrSelfApproval):
		httpx.Error(w, http.StatusForbidden, "HR-APR-004", "Anda tidak boleh menyetujui pengajuan sendiri.", nil)
	default:
		return false
	}
	return true
}

func writeErr(w http.ResponseWriter, err error) {
	var ie *InputError
	switch {
	case WriteError(w, err):
	case errors.As(err, &ie):
		httpx.Error(w, http.StatusBadRequest, "HR-APR-001", "Input tidak valid.", map[string]any{"fields": ie.Fields})
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "HR-APR-002", "Data tidak ditemukan.", nil)
	default:
		slog.Error("approval", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
	}
}

func (h *Handler) inbox(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.Inbox(r.Context(), p.CompanyID, InboxActor(p))
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) accounts(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.Accounts(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) steps(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	typ := chi.URLParam(r, "type")
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil || !validType(typ) {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "Jenis atau id pengajuan tidak valid.", nil)
		return
	}
	items, err := h.svc.Steps(r.Context(), p.CompanyID, typ, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) listFlows(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.ListFlows(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) setFlow(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in FlowInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	items, err := h.svc.SetFlow(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) listDelegations(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.ListDelegations(r.Context(), p.CompanyID, p.AccountID, p.Can("settings", "view"))
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createDelegation(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in DelegationInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.CreateDelegation(r.Context(), p.CompanyID, p.AccountID, p.Can("settings", "edit"), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, item)
}

func (h *Handler) deleteDelegation(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id tidak valid.", nil)
		return
	}
	if err := h.svc.DeleteDelegation(r.Context(), p.CompanyID, p.AccountID, p.Can("settings", "edit"), id); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
