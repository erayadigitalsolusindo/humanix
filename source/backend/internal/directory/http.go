package directory

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/platform/httpx"
	"eraya-hr/backend/internal/rbac"
)

type Handler struct {
	svc  *Service
	auth *auth.Service

	iasBrand IASBrand // nil = whitelabel tidak dikirim ke IAS
}

func NewHandler(svc *Service, authSvc *auth.Service) *Handler {
	return &Handler{svc: svc, auth: authSvc}
}

func (h *Handler) Routes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(h.auth.Authenticate)
		r.Get("/api/v1/companies", h.listCompanies)
		r.Post("/api/v1/companies", h.createCompany)
		r.Put("/api/v1/companies/{id}", h.updateCompany)
		r.Get("/api/v1/brand/status", h.brandStatus)
		r.Put("/api/v1/brand", h.saveBrand)
		r.With(auth.Require("members", "view")).Get("/api/v1/roles", h.listRoles)
		r.With(auth.Require("members", "edit")).Post("/api/v1/roles", h.createRole)
		r.With(auth.Require("members", "edit")).Put("/api/v1/roles/{id}", h.updateRole)
		r.With(auth.Require("members", "edit")).Delete("/api/v1/roles/{id}", h.deleteRole)
		r.With(auth.Require("members", "view")).Get("/api/v1/members", h.listMembers)
		r.With(auth.Require("members", "create")).Post("/api/v1/members", h.createMember)
		r.With(auth.Require("members", "edit")).Put("/api/v1/members/{account_id}/role", h.updateMemberRole)
		r.With(auth.Require("app_access", "edit")).Put("/api/v1/members/{account_id}/apps", h.setMemberApps)
		r.With(auth.Require("members", "edit")).Put("/api/v1/members/{account_id}/password", h.setMemberPassword)
		r.With(auth.Require("members", "edit")).Post("/api/v1/members/{account_id}/verify-email", h.verifyMemberEmail)
		r.With(auth.Require("members", "view")).Get("/api/v1/members/invitations", h.listInvitations)
		r.With(auth.Require("members", "create")).Post("/api/v1/members/invitations", h.invite)
		r.With(auth.Require("members", "create")).Delete("/api/v1/members/invitations/{id}", h.revokeInvitation)
	})
	r.Get("/api/v1/brand", h.getBrand)
	r.Get("/api/v1/brand/{image:logo|favicon|login-bg}", h.brandImage)
	r.Post("/api/v1/invitations/lookup", h.invitationInfo)
	r.Post("/api/v1/invitations/accept", h.acceptInvitation)
}

func (h *Handler) listRoles(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	roles, err := h.svc.ListRoles(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": roles, "modules": rbac.Modules, "actions": rbac.Actions, "module_actions": rbac.ModuleActions})
}

func (h *Handler) createRole(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in RoleDefInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	role, err := h.svc.CreateRole(r.Context(), p, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, role)
}

func (h *Handler) updateRole(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id tidak valid.", nil)
		return
	}
	var in RoleDefInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	role, err := h.svc.UpdateRole(r.Context(), p, id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, role)
}

func (h *Handler) deleteRole(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id tidak valid.", nil)
		return
	}
	if err := h.svc.DeleteRole(r.Context(), p, id); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listMembers(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	members, err := h.svc.ListMembers(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return
	}
	for i := range members {
		members[i] = visible(p, members[i])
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
	httpx.JSON(w, http.StatusCreated, visible(p, m))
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
	httpx.JSON(w, http.StatusOK, visible(p, m))
}

// visible menyembunyikan akses aplikasi dari pemanggil tanpa app_access:view.
func visible(p auth.Principal, m Member) Member {
	if !p.Can("app_access", "view") {
		m.Apps, m.IASRole, m.IASSyncPending, m.IASSyncError = nil, "", false, ""
	}
	return m
}

func (h *Handler) setMemberApps(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "account_id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "account_id tidak valid.", nil)
		return
	}
	var in AppsInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	if _, err := h.svc.SetMemberApps(r.Context(), p.CompanyID, p.AccountID, id, in); err != nil {
		writeErr(w, err)
		return
	}
	// Tersimpan dulu, lalu dikirim; respons memuat hasilnya (ias_sync_pending, ias_sync_error).
	h.auth.SyncIAS(r.Context(), p.CompanyID, id)
	m, err := h.svc.Member(r.Context(), p.CompanyID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, m)
}

func (h *Handler) setMemberPassword(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "account_id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "account_id tidak valid.", nil)
		return
	}
	var in PasswordInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	if err := h.svc.SetMemberPassword(r.Context(), p.CompanyID, p.AccountID, id, in); err != nil {
		writeErr(w, err)
		return
	}
	h.auth.PushIAS(uuid.Nil, id)
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) verifyMemberEmail(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "account_id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "account_id tidak valid.", nil)
		return
	}
	m, err := h.svc.VerifyMemberEmail(r.Context(), p.CompanyID, p.AccountID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	h.auth.PushIAS(uuid.Nil, id)
	httpx.JSON(w, http.StatusOK, visible(p, m))
}

func writeErr(w http.ResponseWriter, err error) {
	var ie *InputError
	switch {
	case errors.As(err, &ie):
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "Input tidak valid.", map[string]any{"fields": ie.Fields})
	case errors.Is(err, ErrEmailTaken):
		httpx.Error(w, http.StatusConflict, "HR-DIR-001", "Email sudah terdaftar.", nil)
	case errors.Is(err, ErrNotOrgOwner):
		httpx.Error(w, http.StatusForbidden, "HR-DIR-017", "Hanya pemilik organisasi yang bisa menambah atau mengubah perusahaan.", nil)
	case errors.Is(err, ErrBrandOwner):
		httpx.Error(w, http.StatusForbidden, "HR-DIR-019", "Hanya pemilik organisasi utama yang bisa mengubah whitelabel.", nil)
	case errors.Is(err, ErrIASOff):
		httpx.Error(w, http.StatusServiceUnavailable, "HR-DIR-018", "IAS belum dihubungkan di server. Isi IAS_WEB_URL dan IAS_SSO_CLIENT_SECRET.", nil)
	case errors.Is(err, ErrOwnerRole):
		httpx.Error(w, http.StatusForbidden, "HR-DIR-003", "Peran owner tidak bisa diberikan atau diubah.", nil)
	case errors.Is(err, auth.ErrAppAccess):
		httpx.Error(w, http.StatusForbidden, "HR-DIR-015", "Akun atau peran ini menyangkut akses IAS; hanya pemegang izin Akses aplikasi yang boleh melakukannya.", nil)
	case errors.Is(err, auth.ErrShared):
		httpx.Error(w, http.StatusForbidden, "HR-DIR-021", "Akun ini juga dipakai di perusahaan lain. Hanya pemilik akun, atau admin di semua perusahaan itu, yang bisa mengubahnya.", nil)
	case errors.Is(err, ErrOwnerApp):
		httpx.Error(w, http.StatusForbidden, "HR-DIR-016", "Akses HR milik Administrator tidak bisa dicabut.", nil)
	case errors.Is(err, ErrSelfRole):
		httpx.Error(w, http.StatusForbidden, "HR-DIR-004", "Anda tidak boleh mengubah peran sendiri.", nil)
	case errors.Is(err, ErrMemberNotFound):
		httpx.Error(w, http.StatusNotFound, "HR-DIR-005", "Anggota tidak ditemukan.", nil)
	case errors.Is(err, ErrInviteInvalid):
		httpx.Error(w, http.StatusNotFound, "HR-DIR-007", "Undangan tidak valid, sudah dipakai, atau kedaluwarsa.", nil)
	case errors.Is(err, ErrMailOff):
		httpx.Error(w, http.StatusServiceUnavailable, "HR-DIR-008", "Pengiriman email belum dikonfigurasi di server; tambahkan anggota langsung dengan kata sandi.", nil)
	case errors.Is(err, ErrWrongPassword):
		httpx.Error(w, http.StatusUnauthorized, "HR-DIR-009", "Email ini sudah punya akun; masukkan kata sandi akun tersebut.", nil)
	case errors.Is(err, ErrRoleTaken):
		httpx.Error(w, http.StatusConflict, "HR-DIR-010", "Nama peran sudah dipakai.", nil)
	case errors.Is(err, ErrRoleInUse):
		httpx.Error(w, http.StatusConflict, "HR-DIR-011", "Peran masih dipakai anggota atau alur approval.", nil)
	case errors.Is(err, ErrRoleNotFound):
		httpx.Error(w, http.StatusNotFound, "HR-DIR-012", "Peran tidak ditemukan.", nil)
	case errors.Is(err, ErrRoleLocked):
		httpx.Error(w, http.StatusForbidden, "HR-DIR-013", "Peran bawaan sistem tidak bisa dihapus.", nil)
	case errors.Is(err, ErrEscalation), errors.Is(err, auth.ErrOutranked):
		httpx.Error(w, http.StatusForbidden, "HR-DIR-014", "Anda tidak boleh memberi izin yang tidak Anda miliki.", nil)
	case errors.Is(err, ErrAlreadyMember):
		httpx.Error(w, http.StatusConflict, "HR-DIR-006", "Akun dengan email ini sudah menjadi anggota perusahaan.", nil)
	default:
		slog.Error("directory", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
	}
}

func (h *Handler) listInvitations(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.ListInvitations(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) invite(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in InviteInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	inv, err := h.svc.Invite(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, inv)
}

func (h *Handler) revokeInvitation(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id undangan tidak valid.", nil)
		return
	}
	if err := h.svc.RevokeInvitation(r.Context(), p.CompanyID, p.AccountID, id); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// invitationInfo & acceptInvitation tanpa login: token dikirim di body (bukan URL) agar tidak tercatat di log akses.
func (h *Handler) invitationInfo(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token string `json:"token"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	info, err := h.svc.InvitationInfo(r.Context(), in.Token)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, info)
}

func (h *Handler) acceptInvitation(w http.ResponseWriter, r *http.Request) {
	var in AcceptInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	if err := h.svc.AcceptInvitation(r.Context(), in); err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "accepted"})
}
