package directory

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
		r.Get("/api/v1/companies", h.listCompanies)
		r.Post("/api/v1/companies", h.createCompany)
		r.With(auth.Require("members", "view")).Get("/api/v1/roles", h.listRoles)
		r.With(auth.Require("members", "view")).Get("/api/v1/members", h.listMembers)
		r.With(auth.Require("members", "create")).Post("/api/v1/members", h.createMember)
		r.With(auth.Require("members", "edit")).Put("/api/v1/members/{account_id}/role", h.updateMemberRole)
	})
}

func (h *Handler) listCompanies(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	companies, err := h.svc.ListCompanies(r.Context(), p.AccountID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": companies})
}

func (h *Handler) createCompany(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in CompanyInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	co, err := h.svc.CreateCompany(r.Context(), p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, co)
}

func (h *Handler) listRoles(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	roles, err := h.svc.ListRoles(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": roles})
}

func (h *Handler) listMembers(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	members, err := h.svc.ListMembers(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": members})
}

func (h *Handler) createMember(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in MemberInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	m, err := h.svc.CreateMember(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, m)
}

func (h *Handler) updateMemberRole(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "account_id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "account_id tidak valid.", nil)
		return
	}
	var in RoleInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	m, err := h.svc.UpdateMemberRole(r.Context(), p.CompanyID, p.AccountID, id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, m)
}

func writeErr(w http.ResponseWriter, err error) {
	var ie *InputError
	switch {
	case errors.As(err, &ie):
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "Input tidak valid.", map[string]any{"fields": ie.Fields})
	case errors.Is(err, ErrEmailTaken):
		httpx.Error(w, http.StatusConflict, "HR-DIR-001", "Email sudah terdaftar.", nil)
	case errors.Is(err, ErrNoOrganization):
		httpx.Error(w, http.StatusConflict, "HR-DIR-002", "Akun belum terhubung ke organisasi.", nil)
	case errors.Is(err, ErrOwnerRole):
		httpx.Error(w, http.StatusForbidden, "HR-DIR-003", "Peran owner tidak bisa diberikan atau diubah.", nil)
	case errors.Is(err, ErrSelfRole):
		httpx.Error(w, http.StatusForbidden, "HR-DIR-004", "Anda tidak boleh mengubah peran sendiri.", nil)
	case errors.Is(err, ErrMemberNotFound):
		httpx.Error(w, http.StatusNotFound, "HR-DIR-005", "Anggota tidak ditemukan.", nil)
	case errors.Is(err, ErrAlreadyMember):
		httpx.Error(w, http.StatusConflict, "HR-DIR-006", "Akun dengan email ini sudah menjadi anggota perusahaan.", nil)
	default:
		slog.Error("directory", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
	}
}
