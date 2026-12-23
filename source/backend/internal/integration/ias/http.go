package ias

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"

	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/platform/httpx"
)

type Handler struct {
	client *Client
	store  *Store
	auth   *auth.Service
}

func NewHandler(client *Client, store *Store, authSvc *auth.Service) *Handler {
	return &Handler{client: client, store: store, auth: authSvc}
}

func (h *Handler) Routes(r chi.Router) {
	r.With(h.auth.Authenticate, auth.Require("ias", "view")).
		Get("/api/v1/integration/ias", h.status)
	r.With(h.auth.Authenticate, auth.Require("ias", "edit")).
		Put("/api/v1/integration/ias", h.save)
	r.With(h.auth.Authenticate, auth.Require("ias", "edit")).
		Delete("/api/v1/integration/ias", h.remove)
	r.With(h.auth.Authenticate, auth.Require("ias", "view")).
		Get("/api/v1/integration/ias/test", h.test)
	r.With(h.auth.Authenticate, auth.Require("ias", "view")).
		Get("/api/v1/integration/ias/accounts", h.accounts)
	r.With(h.auth.Authenticate, auth.Require("app_access", "view")).
		Get("/api/v1/integration/ias/roles", h.roles)
	r.With(h.auth.Authenticate, auth.Require("app_access", "view")).
		Get("/api/v1/integration/ias/role-permissions", h.rolePermissions)
	r.With(h.auth.Authenticate, auth.Require("app_access", "edit")).
		Put("/api/v1/integration/ias/role-permissions/{role}", h.setRolePermissions)
}

func (h *Handler) status(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	if h.store == nil {
		httpx.JSON(w, http.StatusOK, Status{BaseURL: h.client.cfg.BaseURL, KeyID: h.client.cfg.KeyID, HasSecret: h.client.cfg.Secret != "", Configured: h.client.Configured(), EnvConfigured: h.client.Configured(), Source: sourceOf(h.client.cfg)})
		return
	}
	st, err := h.store.Status(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, st)
}

func sourceOf(cfg Config) string {
	if cfg.BaseURL != "" && cfg.KeyID != "" && cfg.Secret != "" {
		return "env"
	}
	return "none"
}

func (h *Handler) save(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	if h.store == nil {
		httpx.Error(w, http.StatusServiceUnavailable, "HR-IAS-006", "Penyimpanan kredensial IAS tidak tersedia.", nil)
		return
	}
	var in CredentialInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	st, err := h.store.Save(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, st)
}

func (h *Handler) remove(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	if h.store == nil {
		httpx.Error(w, http.StatusServiceUnavailable, "HR-IAS-006", "Penyimpanan kredensial IAS tidak tersedia.", nil)
		return
	}
	st, err := h.store.Delete(r.Context(), p.CompanyID, p.AccountID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, st)
}

func writeErr(w http.ResponseWriter, err error) {
	var ie *InputError
	if errors.As(err, &ie) {
		httpx.Error(w, http.StatusBadRequest, "HR-IAS-007", "Input kredensial IAS tidak valid.", map[string]any{"fields": ie.Fields})
		return
	}
	slog.Error("ias settings", "err", err)
	httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
}

// clientFor memakai kredensial perusahaan (DB) atau environment.
func (h *Handler) clientFor(w http.ResponseWriter, r *http.Request) (*Client, bool) {
	if h.store == nil {
		return h.client, true
	}
	p, _ := auth.From(r.Context())
	c, err := h.store.ClientFor(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return nil, false
	}
	return c, true
}

// writeRemoteErr memakai 424, bukan 502: Cloudflare mengganti isi jawaban 502 sehingga pesannya tidak sampai ke pengguna.
func writeRemoteErr(w http.ResponseWriter, op string, err error) {
	if errors.Is(err, ErrNotConfigured) {
		httpx.Error(w, http.StatusServiceUnavailable, "HR-IAS-001", "Kredensial IAS belum diatur di server.", nil)
		return
	}
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		slog.Warn(op, "status", apiErr.Status, "body", apiErr.Body)
		if strings.Contains(apiErr.Body, `"insufficient_scope"`) {
			httpx.Error(w, http.StatusFailedDependency, "HR-IAS-008", "Kunci API IAS belum punya scope yang dibutuhkan. Centang scope itu di IAS, menu Pengaturan > API.", nil)
			return
		}
		if apiErr.Status == http.StatusNotFound || apiErr.Status == http.StatusMethodNotAllowed {
			httpx.Error(w, http.StatusFailedDependency, "HR-IAS-009", "Versi IAS belum mendukung fitur ini. Perbarui IAS.", nil)
			return
		}
		httpx.Error(w, http.StatusFailedDependency, "HR-IAS-002", "IAS menolak permintaan. Periksa kunci API, scope, dan whitelist IP.", nil)
		return
	}
	slog.Warn(op, "err", err)
	httpx.Error(w, http.StatusFailedDependency, "HR-IAS-003", "Gagal terhubung ke IAS.", nil)
}

// test mencoba GET /api/v1/company di IAS.
func (h *Handler) test(w http.ResponseWriter, r *http.Request) {
	client, ok := h.clientFor(w, r)
	if !ok {
		return
	}
	co, err := client.GetCompany(r.Context())
	if err != nil {
		writeRemoteErr(w, "ias test", err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"status": "ok", "company": co})
}

// roles mengembalikan peran IAS untuk pilihan akses di /members.
func (h *Handler) roles(w http.ResponseWriter, r *http.Request) {
	client, ok := h.clientFor(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), callTimeout)
	defer cancel()
	items, err := client.GetRoles(ctx)
	if err != nil {
		writeRemoteErr(w, "ias roles", err)
		return
	}
	items = slices.DeleteFunc(items, func(x Role) bool { return x.Key == "owner" })
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

// rolePermissions dibaca langsung dari IAS; HR tidak menyimpan salinannya.
func (h *Handler) rolePermissions(w http.ResponseWriter, r *http.Request) {
	client, ok := h.clientFor(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), callTimeout)
	defer cancel()
	out, err := client.GetRolePermissions(ctx)
	if err != nil {
		writeRemoteErr(w, "ias role permissions", err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) setRolePermissions(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Permissions []Perm `json:"permissions"`
	}
	if err := httpx.Decode(r, &in); err != nil || in.Permissions == nil {
		httpx.Error(w, http.StatusBadRequest, "HR-IAS-007", "Daftar izin tidak valid.", nil)
		return
	}
	client, ok := h.clientFor(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), callTimeout)
	defer cancel()
	role := chi.URLParam(r, "role")
	if err := client.PutRolePermissions(ctx, role, in.Permissions); err != nil {
		writeRemoteErr(w, "ias set role permissions", err)
		return
	}
	// IAS sudah berubah: admin yang menutup halaman tidak membatalkan log, dan log yang gagal tidak dilaporkan sebagai gagal simpan.
	if p, _ := auth.From(r.Context()); h.store != nil {
		if err := h.store.LogRolePermissions(context.WithoutCancel(r.Context()), p.CompanyID, p.AccountID, role, in.Permissions); err != nil {
			slog.Error("ias role permissions log", "err", err)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// accounts mengembalikan akun aktif non-grup IAS untuk pilihan mapping jurnal payroll.
func (h *Handler) accounts(w http.ResponseWriter, r *http.Request) {
	client, ok := h.clientFor(w, r)
	if !ok {
		return
	}
	all, err := client.GetAccounts(r.Context())
	if err != nil {
		writeRemoteErr(w, "ias accounts", err)
		return
	}
	items := make([]Account, 0, len(all))
	for _, a := range all {
		if a.Active && !a.IsGroup {
			items = append(items, a)
		}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}
