package employee

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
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
		r.With(auth.Require("employees", "view")).Get("/api/v1/employees", h.list)
		// ESS: data karyawan sendiri (baca saja), cukup login
		r.Get("/api/mobile/v1/me/profile", h.myProfile)
		r.Put("/api/mobile/v1/me/photo", h.setMyPhoto)
		r.With(auth.Require("employees", "create")).Post("/api/v1/employees", h.create)
		r.With(auth.Require("employees", "create")).Post("/api/v1/employees/import", h.importCSV)
		r.With(auth.Require("employees", "view")).Get("/api/v1/employees/{id}", h.get)
		r.With(auth.Require("employees", "edit")).Put("/api/v1/employees/{id}", h.update)
		r.With(auth.Require("employees", "edit")).Put("/api/v1/employees/{id}/work-anywhere", h.setWorkAnywhere)
		r.With(auth.Require("employees", "edit")).Put("/api/v1/employees/{id}/bank", h.setBank)
		r.With(auth.Require("employees", "edit")).Delete("/api/v1/employees/{id}/device", h.resetDevice)
		r.With(auth.Require("employees", "delete")).Delete("/api/v1/employees/{id}", h.deactivate)
		r.With(auth.Require("employees", "view")).Get("/api/v1/employees/{id}/contracts", h.listContracts)
		r.With(auth.Require("employees", "edit")).Post("/api/v1/employees/{id}/contracts", h.createContract)
	})
}

func writeErr(w http.ResponseWriter, err error) {
	var ie *InputError
	switch {
	case errors.As(err, &ie):
		httpx.Error(w, http.StatusBadRequest, "HR-EMP-001", "Input tidak valid.", map[string]any{"fields": ie.Fields})
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "HR-EMP-002", "Karyawan tidak ditemukan.", nil)
	case errors.Is(err, ErrConflict):
		httpx.Error(w, http.StatusConflict, "HR-EMP-003", "Nomor karyawan, NIK, atau nomor kontrak sudah dipakai.", nil)
	case errors.Is(err, ErrNotLinked):
		httpx.Error(w, http.StatusForbidden, "HR-EMP-004", "Akun Anda belum tertaut ke data karyawan. Hubungi admin HR.", nil)
	default:
		slog.Error("employee", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
	}
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	q := r.URL.Query()
	f := ListFilter{Search: q.Get("search"), Status: q.Get("status"), Page: 1, Limit: 50}
	if raw := q.Get("page"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			f.Page = n
		}
	}
	if raw := q.Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			f.Limit = n
		}
	}
	if raw := q.Get("department_id"); raw != "" {
		if id, err := uuid.Parse(raw); err == nil {
			f.DepartmentID = &id
		}
	}
	res, err := h.svc.List(r.Context(), p.CompanyID, f)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, res)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in EmployeeInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.Create(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, item)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id karyawan tidak valid.", nil)
		return
	}
	item, err := h.svc.Get(r.Context(), p.CompanyID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, item)
}

func (h *Handler) setWorkAnywhere(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id karyawan tidak valid.", nil)
		return
	}
	var in struct {
		WorkAnywhere bool `json:"work_anywhere"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.SetWorkAnywhere(r.Context(), p.CompanyID, p.AccountID, id, in.WorkAnywhere)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, item)
}

func (h *Handler) setBank(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id karyawan tidak valid.", nil)
		return
	}
	var in BankInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.SetBank(r.Context(), p.CompanyID, p.AccountID, id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, item)
}

func (h *Handler) resetDevice(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id karyawan tidak valid.", nil)
		return
	}
	if err := h.svc.ResetDevice(r.Context(), p.CompanyID, p.AccountID, id); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id karyawan tidak valid.", nil)
		return
	}
	var in EmployeeInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.Update(r.Context(), p.CompanyID, p.AccountID, id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, item)
}

func (h *Handler) deactivate(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id karyawan tidak valid.", nil)
		return
	}
	if err := h.svc.Deactivate(r.Context(), p.CompanyID, p.AccountID, id); err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) listContracts(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id karyawan tidak valid.", nil)
		return
	}
	items, err := h.svc.ListContracts(r.Context(), p.CompanyID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createContract(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id karyawan tidak valid.", nil)
		return
	}
	var in ContractInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.CreateContract(r.Context(), p.CompanyID, p.AccountID, id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, item)
}

type importInput struct {
	CSV    string `json:"csv"`
	DryRun bool   `json:"dry_run"`
}

func (h *Handler) importCSV(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in importInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	if strings.TrimSpace(in.CSV) == "" {
		httpx.Error(w, http.StatusBadRequest, "HR-EMP-001", "CSV wajib diisi.", map[string]any{"fields": map[string]string{"csv": "wajib diisi"}})
		return
	}
	rep, err := h.svc.ImportCSV(r.Context(), p.CompanyID, p.AccountID, in.CSV, in.DryRun)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, rep)
}

func (h *Handler) myProfile(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	ref, err := h.svc.ResolveForAccount(r.Context(), p.CompanyID, p.AccountID)
	if err != nil {
		writeErr(w, err)
		return
	}
	e, err := h.svc.Get(r.Context(), p.CompanyID, ref.ID)
	if err != nil {
		writeErr(w, err)
		return
	}
	photo, err := h.svc.MyPhoto(r.Context(), p.CompanyID, ref.ID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, struct {
		Employee
		Photo string `json:"photo"`
	}{e, photo})
}

func (h *Handler) setMyPhoto(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in struct {
		Photo string `json:"photo"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	if err := h.svc.SetMyPhoto(r.Context(), p.CompanyID, p.AccountID, in.Photo); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
