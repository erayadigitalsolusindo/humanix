package asset

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/platform/httpx"
	"eraya-hr/backend/internal/platform/table"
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
		r.With(auth.Require("assets", "view")).Get("/api/v1/assets", h.list)
		r.With(auth.Require("assets", "view")).Get("/api/v1/assets/assignments", h.assignments)
		r.With(auth.Require("assets", "create")).Post("/api/v1/assets", h.create)
		r.With(auth.Require("assets", "edit")).Put("/api/v1/assets/{id}", h.update)
		r.With(auth.Require("assets", "edit")).Post("/api/v1/assets/{id}/assign", h.assign)
		r.With(auth.Require("assets", "edit")).Post("/api/v1/assets/{id}/return", h.returnAsset)
		r.With(auth.Require("assets", "delete")).Delete("/api/v1/assets/{id}", h.delete)
		r.With(auth.Require("assets", "view")).Get("/api/v1/assets/{id}/maintenance", h.maintenances)
		r.With(auth.Require("assets", "edit")).Post("/api/v1/assets/{id}/maintenance", h.addMaintenance)
		r.With(auth.Require("assets", "edit")).Delete("/api/v1/assets/{id}/maintenance/{maintenanceID}", h.deleteMaintenance)
	})
}

func writeErr(w http.ResponseWriter, err error) {
	var ie *InputError
	switch {
	case errors.As(err, &ie):
		httpx.Error(w, http.StatusBadRequest, "HR-AST-001", "Input tidak valid.", map[string]any{"fields": ie.Fields})
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "HR-AST-002", "Aset tidak ditemukan.", nil)
	case errors.Is(err, ErrConflict):
		httpx.Error(w, http.StatusConflict, "HR-AST-003", "Kode aset sudah dipakai.", nil)
	case errors.Is(err, ErrAssigned):
		httpx.Error(w, http.StatusConflict, "HR-AST-004", "Aset masih dipegang karyawan. Kembalikan dulu sebelum diserahkan atau dihapus.", nil)
	case errors.Is(err, ErrNotAssigned):
		httpx.Error(w, http.StatusConflict, "HR-AST-005", "Aset tidak sedang dipegang karyawan.", nil)
	case errors.Is(err, ErrUnavailable):
		httpx.Error(w, http.StatusConflict, "HR-AST-007", "Aset sedang diperbaiki, hilang, atau sudah dilepas. Ubah statusnya menjadi Aktif sebelum diserahkan.", nil)
	case errors.Is(err, ErrEmployeeNotFound):
		httpx.Error(w, http.StatusNotFound, "HR-AST-006", "Karyawan aktif tidak ditemukan.", nil)
	default:
		slog.Error("asset", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
	}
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

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	employeeID, ok := queryUUID(r, "employee_id")
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "employee_id tidak valid.", nil)
		return
	}
	q := r.URL.Query()
	items, err := h.svc.List(r.Context(), p.CompanyID, employeeID, q.Get("category"), q.Get("status"), q.Get("search"))
	if err != nil {
		writeErr(w, err)
		return
	}
	if format := q.Get("format"); format == "csv" || format == "xlsx" {
		rows := make([][]string, len(items))
		str := func(v *string) string {
			if v == nil {
				return ""
			}
			return *v
		}
		for i, a := range items {
			rows[i] = []string{a.Code, a.Name, a.Category, str(a.SerialNo), a.Status, a.Condition, a.Location, str(a.EmployeeName), a.Department,
				str(a.PurchaseDate), strconv.FormatInt(a.PurchasePrice, 10), strconv.Itoa(a.UsefulLifeMonths), strconv.FormatInt(a.BookValue, 10),
				str(a.WarrantyUntil), strconv.FormatInt(a.MaintenanceCost, 10), str(a.NextServiceDate), a.Notes}
		}
		if err := table.Write(w, format, "inventaris-aset.csv", []string{"code", "name", "category", "serial_no", "status", "condition", "location", "holder", "department",
			"purchase_date", "purchase_price", "useful_life_months", "book_value", "warranty_until", "maintenance_cost", "next_service_date", "notes"}, rows); err != nil {
			writeErr(w, err)
		}
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) assignments(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	assetID, ok := queryUUID(r, "asset_id")
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "asset_id tidak valid.", nil)
		return
	}
	employeeID, ok := queryUUID(r, "employee_id")
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "employee_id tidak valid.", nil)
		return
	}
	items, err := h.svc.Assignments(r.Context(), p.CompanyID, assetID, employeeID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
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

func assetIDParam(r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	return id, err == nil
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := assetIDParam(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id aset tidak valid.", nil)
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

func (h *Handler) assign(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := assetIDParam(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id aset tidak valid.", nil)
		return
	}
	var in AssignInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	a, err := h.svc.Assign(r.Context(), p.CompanyID, p.AccountID, id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, a)
}

func (h *Handler) returnAsset(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := assetIDParam(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id aset tidak valid.", nil)
		return
	}
	var in ReturnInput // body opsional
	if err := httpx.Decode(r, &in); err != nil && !errors.Is(err, io.EOF) {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	a, err := h.svc.Return(r.Context(), p.CompanyID, p.AccountID, id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, a)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := assetIDParam(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id aset tidak valid.", nil)
		return
	}
	if err := h.svc.Delete(r.Context(), p.CompanyID, p.AccountID, id); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) maintenances(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := assetIDParam(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id aset tidak valid.", nil)
		return
	}
	items, err := h.svc.Maintenances(r.Context(), p.CompanyID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) addMaintenance(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := assetIDParam(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id aset tidak valid.", nil)
		return
	}
	var in MaintenanceInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	m, err := h.svc.AddMaintenance(r.Context(), p.CompanyID, p.AccountID, id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, m)
}

func (h *Handler) deleteMaintenance(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := assetIDParam(r)
	mid, err := uuid.Parse(chi.URLParam(r, "maintenanceID"))
	if !ok || err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id tidak valid.", nil)
		return
	}
	if err := h.svc.DeleteMaintenance(r.Context(), p.CompanyID, p.AccountID, id, mid); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
