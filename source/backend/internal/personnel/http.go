package personnel

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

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
		view, edit := auth.Require("employees", "view"), auth.Require("employees", "edit")
		r.With(view).Get("/api/v1/employee-documents/expiring", h.expiring)
		r.With(view).Get("/api/v1/employee-stats", h.stats)
		r.With(view).Get("/api/v1/employees/{id}/documents", h.listDocs)
		r.With(edit).Post("/api/v1/employees/{id}/documents", h.createDoc)
		r.With(view).Get("/api/v1/employees/{id}/documents/{docID}/content", h.docContent)
		r.With(edit).Put("/api/v1/employees/{id}/documents/{docID}", h.updateDoc)
		r.With(edit).Delete("/api/v1/employees/{id}/documents/{docID}", h.deleteDoc)
		r.With(view).Get("/api/v1/employees/{id}/family", h.family)
		r.With(edit).Post("/api/v1/employees/{id}/family", h.createFamily)
		r.With(edit).Put("/api/v1/employees/{id}/family/{memberID}", h.updateFamily)
		r.With(edit).Delete("/api/v1/employees/{id}/family/{memberID}", h.deleteFamily)
		// Field khusus karyawan per perusahaan.
		r.With(view).Get("/api/v1/employee-fields", h.listFieldDefs)
		r.With(view).Get("/api/v1/employee-fields/values", h.fieldMatrix)
		r.With(auth.Require("employee_fields", "create")).Post("/api/v1/employee-fields", h.createFieldDef)
		r.With(auth.Require("employee_fields", "edit")).Put("/api/v1/employee-fields/{fieldID}", h.updateFieldDef)
		r.With(auth.Require("employee_fields", "delete")).Delete("/api/v1/employee-fields/{fieldID}", h.deleteFieldDef)
		r.With(view).Get("/api/v1/employees/{id}/fields", h.employeeFields)
		r.With(edit).Put("/api/v1/employees/{id}/fields", h.setEmployeeFields)
		// ESS: dokumen & keluarga milik sendiri (baca saja), cukup login; karyawan dari token.
		r.Get("/api/mobile/v1/me/documents", h.myDocs)
		r.Get("/api/mobile/v1/me/documents/{docID}/content", h.myDocContent)
		r.Get("/api/mobile/v1/me/family", h.myFamily)
		r.Get("/api/mobile/v1/me/fields", h.myFields)
	})
}

// me: karyawan milik akun login; false = respons galat sudah ditulis.
func (h *Handler) me(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, bool) {
	p, _ := auth.From(r.Context())
	ref, err := h.emp.ResolveForAccount(r.Context(), p.CompanyID, p.AccountID)
	if errors.Is(err, employee.ErrNotLinked) {
		httpx.Error(w, http.StatusForbidden, "HR-EMP-004", "Akun Anda belum tertaut ke data karyawan. Hubungi admin HR.", nil)
		return uuid.Nil, uuid.Nil, false
	}
	if err != nil {
		writeErr(w, err)
		return uuid.Nil, uuid.Nil, false
	}
	return p.CompanyID, ref.ID, true
}

func (h *Handler) myDocs(w http.ResponseWriter, r *http.Request) {
	co, emp, ok := h.me(w, r)
	if !ok {
		return
	}
	items, err := h.svc.ListDocuments(r.Context(), co, emp)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) myDocContent(w http.ResponseWriter, r *http.Request) {
	co, emp, ok := h.me(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "docID"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id tidak valid.", nil)
		return
	}
	name, content, err := h.svc.DocumentContent(r.Context(), co, emp, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"file_name": name, "content": content})
}

func (h *Handler) myFamily(w http.ResponseWriter, r *http.Request) {
	co, emp, ok := h.me(w, r)
	if !ok {
		return
	}
	sum, err := h.svc.Family(r.Context(), co, emp)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, sum)
}

func writeErr(w http.ResponseWriter, err error) {
	var ie *InputError
	switch {
	case errors.As(err, &ie):
		httpx.Error(w, http.StatusBadRequest, "HR-EMP-101", "Input tidak valid.", map[string]any{"fields": ie.Fields})
	case errors.Is(err, ErrEmployeeNotFound):
		httpx.Error(w, http.StatusNotFound, "HR-EMP-002", "Karyawan tidak ditemukan.", nil)
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "HR-EMP-102", "Dokumen atau anggota keluarga tidak ditemukan.", nil)
	case errors.Is(err, ErrFieldNotFound):
		httpx.Error(w, http.StatusNotFound, "HR-EMP-103", "Field khusus tidak ditemukan.", nil)
	case errors.Is(err, ErrFieldConflict):
		httpx.Error(w, http.StatusConflict, "HR-EMP-104", "Key field sudah dipakai.", nil)
	default:
		slog.Error("personnel", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
	}
}

// ids membaca {id} dan (opsional) parameter id kedua; false = respons galat sudah ditulis.
func ids(w http.ResponseWriter, r *http.Request, second string) (uuid.UUID, uuid.UUID, bool) {
	emp, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id karyawan tidak valid.", nil)
		return uuid.Nil, uuid.Nil, false
	}
	if second == "" {
		return emp, uuid.Nil, true
	}
	sub, err := uuid.Parse(chi.URLParam(r, second))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id tidak valid.", nil)
		return uuid.Nil, uuid.Nil, false
	}
	return emp, sub, true
}

func badBody(w http.ResponseWriter) {
	httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
}

func (h *Handler) listFieldDefs(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.ListFieldDefs(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) fieldMatrix(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	m, err := h.svc.FieldMatrix(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, m)
}

func (h *Handler) createFieldDef(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in FieldDefInput
	if err := httpx.Decode(r, &in); err != nil {
		badBody(w)
		return
	}
	f, err := h.svc.CreateFieldDef(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, f)
}

func (h *Handler) updateFieldDef(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "fieldID"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id field tidak valid.", nil)
		return
	}
	var in FieldDefInput
	if err := httpx.Decode(r, &in); err != nil {
		badBody(w)
		return
	}
	f, err := h.svc.UpdateFieldDef(r.Context(), p.CompanyID, p.AccountID, id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, f)
}

func (h *Handler) deleteFieldDef(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "fieldID"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id field tidak valid.", nil)
		return
	}
	if err := h.svc.DeleteFieldDef(r.Context(), p.CompanyID, p.AccountID, id); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) employeeFields(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	emp, _, ok := ids(w, r, "")
	if !ok {
		return
	}
	items, err := h.svc.EmployeeFields(r.Context(), p.CompanyID, emp)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) setEmployeeFields(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	emp, _, ok := ids(w, r, "")
	if !ok {
		return
	}
	var in struct {
		Values map[string]string `json:"values"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		badBody(w)
		return
	}
	items, err := h.svc.SetEmployeeFields(r.Context(), p.CompanyID, p.AccountID, emp, in.Values)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) myFields(w http.ResponseWriter, r *http.Request) {
	co, emp, ok := h.me(w, r)
	if !ok {
		return
	}
	items, err := h.svc.EmployeeFields(r.Context(), co, emp)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) expiring(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	days := 30
	if n, err := strconv.Atoi(r.URL.Query().Get("days")); err == nil && n >= 0 && n <= 365 {
		days = n
	}
	items, err := h.svc.ListExpiring(r.Context(), p.CompanyID, days)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items, "days": days})
}

func (h *Handler) listDocs(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	emp, _, ok := ids(w, r, "")
	if !ok {
		return
	}
	items, err := h.svc.ListDocuments(r.Context(), p.CompanyID, emp)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createDoc(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	emp, _, ok := ids(w, r, "")
	if !ok {
		return
	}
	var in DocumentInput
	if err := httpx.DecodeLarge(r, &in); err != nil {
		badBody(w)
		return
	}
	d, err := h.svc.CreateDocument(r.Context(), p.CompanyID, p.AccountID, emp, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, d)
}

func (h *Handler) updateDoc(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	emp, id, ok := ids(w, r, "docID")
	if !ok {
		return
	}
	var in DocumentInput
	if err := httpx.DecodeLarge(r, &in); err != nil {
		badBody(w)
		return
	}
	d, err := h.svc.UpdateDocument(r.Context(), p.CompanyID, p.AccountID, emp, id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, d)
}

func (h *Handler) deleteDoc(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	emp, id, ok := ids(w, r, "docID")
	if !ok {
		return
	}
	if err := h.svc.DeleteDocument(r.Context(), p.CompanyID, p.AccountID, emp, id); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) docContent(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	emp, id, ok := ids(w, r, "docID")
	if !ok {
		return
	}
	name, content, err := h.svc.DocumentContent(r.Context(), p.CompanyID, emp, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"file_name": name, "content": content})
}

func (h *Handler) family(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	emp, _, ok := ids(w, r, "")
	if !ok {
		return
	}
	sum, err := h.svc.Family(r.Context(), p.CompanyID, emp)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, sum)
}

func (h *Handler) createFamily(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	emp, _, ok := ids(w, r, "")
	if !ok {
		return
	}
	var in FamilyInput
	if err := httpx.Decode(r, &in); err != nil {
		badBody(w)
		return
	}
	m, err := h.svc.CreateFamily(r.Context(), p.CompanyID, p.AccountID, emp, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, m)
}

func (h *Handler) updateFamily(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	emp, id, ok := ids(w, r, "memberID")
	if !ok {
		return
	}
	var in FamilyInput
	if err := httpx.Decode(r, &in); err != nil {
		badBody(w)
		return
	}
	m, err := h.svc.UpdateFamily(r.Context(), p.CompanyID, p.AccountID, emp, id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, m)
}

func (h *Handler) deleteFamily(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	emp, id, ok := ids(w, r, "memberID")
	if !ok {
		return
	}
	if err := h.svc.DeleteFamily(r.Context(), p.CompanyID, p.AccountID, emp, id); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
