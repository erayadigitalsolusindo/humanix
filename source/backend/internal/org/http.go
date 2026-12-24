package org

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
		r.With(auth.Require("organization", "view")).Get("/api/v1/branches", h.listBranches)
		r.With(auth.Require("organization", "edit")).Post("/api/v1/branches", h.createBranch)
		r.With(auth.Require("organization", "edit")).Put("/api/v1/branches/{id}", update(h.svc.UpdateBranch))
		r.With(auth.Require("organization", "edit")).Delete("/api/v1/branches/{id}", h.delete(branchDel))
		r.With(auth.Require("organization", "edit")).Put("/api/v1/branches/{id}/active", h.setActive(branchDel))
		r.With(auth.Require("organization", "view")).Get("/api/v1/departments", h.listDepartments)
		r.With(auth.Require("organization", "edit")).Post("/api/v1/departments", h.createDepartment)
		r.With(auth.Require("organization", "edit")).Put("/api/v1/departments/{id}/work-anywhere", h.setDepartmentWorkAnywhere)
		r.With(auth.Require("organization", "edit")).Put("/api/v1/departments/{id}", update(h.svc.UpdateDepartment))
		r.With(auth.Require("organization", "edit")).Delete("/api/v1/departments/{id}", h.delete(departmentDel))
		r.With(auth.Require("organization", "edit")).Put("/api/v1/departments/{id}/active", h.setActive(departmentDel))
		r.With(auth.Require("organization", "view")).Get("/api/v1/positions", h.listPositions)
		r.With(auth.Require("organization", "edit")).Post("/api/v1/positions", h.createPosition)
		r.With(auth.Require("organization", "edit")).Put("/api/v1/positions/{id}", update(h.svc.UpdatePosition))
		r.With(auth.Require("organization", "edit")).Delete("/api/v1/positions/{id}", h.delete(positionDel))
		r.With(auth.Require("organization", "edit")).Put("/api/v1/positions/{id}/active", h.setActive(positionDel))
		r.With(auth.Require("organization", "view")).Get("/api/v1/shifts", h.listShifts)
		r.With(auth.Require("organization", "edit")).Post("/api/v1/shifts", h.createShift)
		r.With(auth.Require("organization", "edit")).Put("/api/v1/shifts/{id}/work-days", h.setShiftWorkDays)
		r.With(auth.Require("organization", "edit")).Put("/api/v1/shifts/{id}", update(h.svc.UpdateShift))
		r.With(auth.Require("organization", "edit")).Delete("/api/v1/shifts/{id}", h.delete(shiftDel))
		r.With(auth.Require("organization", "edit")).Put("/api/v1/shifts/{id}/active", h.setActive(shiftDel))
		r.With(auth.Require("organization", "view")).Get("/api/v1/holidays", h.listHolidays)
		r.With(auth.Require("organization", "edit")).Post("/api/v1/holidays", h.createHoliday)
		r.With(auth.Require("organization", "edit")).Put("/api/v1/holidays/{id}", update(h.svc.UpdateHoliday))
		r.With(auth.Require("organization", "edit")).Delete("/api/v1/holidays/{id}", h.delete(holidayDel))
		r.With(auth.Require("organization", "view")).Get("/api/v1/attendance-locations", h.listLocations)
		r.With(auth.Require("organization", "edit")).Post("/api/v1/attendance-locations", h.createLocation)
		r.With(auth.Require("organization", "edit")).Put("/api/v1/attendance-locations/{id}/allowed-ips", h.setLocationIPs)
		r.With(auth.Require("organization", "edit")).Put("/api/v1/attendance-locations/{id}", update(h.svc.UpdateLocation))
		r.With(auth.Require("organization", "edit")).Delete("/api/v1/attendance-locations/{id}", h.delete(locationDel))
		r.With(auth.Require("organization", "edit")).Put("/api/v1/attendance-locations/{id}/active", h.setActive(locationDel))
		r.With(auth.Require("organization", "view")).Get("/api/v1/teams", h.listTeams)
		r.With(auth.Require("organization", "edit")).Post("/api/v1/teams", h.saveTeam)
		r.With(auth.Require("organization", "edit")).Put("/api/v1/teams/{id}", h.saveTeam)
		r.With(auth.Require("organization", "edit")).Delete("/api/v1/teams/{id}", h.deleteTeam)
	})
}

func writeErr(w http.ResponseWriter, err error) {
	var ie *InputError
	var used *InUseError
	switch {
	case errors.As(err, &ie):
		httpx.Error(w, http.StatusBadRequest, "HR-ORG-001", "Input tidak valid.", map[string]any{"fields": ie.Fields})
	case errors.As(err, &used):
		httpx.Error(w, http.StatusConflict, "HR-ORG-004", "Tidak bisa diubah, dihapus, atau dinonaktifkan karena masih dipakai: "+strings.Join(used.Usage, ", ")+".", map[string]any{"usage": used.Usage})
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "HR-ORG-002", "Data tidak ditemukan.", nil)
	case errors.Is(err, ErrConflict):
		httpx.Error(w, http.StatusConflict, "HR-ORG-003", "Kode atau nama sudah dipakai.", nil)
	default:
		slog.Error("org", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
	}
}

func (h *Handler) listBranches(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.ListBranches(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createBranch(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in BranchInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.CreateBranch(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, item)
}

func (h *Handler) listDepartments(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.ListDepartments(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) setDepartmentWorkAnywhere(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id departemen tidak valid.", nil)
		return
	}
	var in struct {
		WorkAnywhere bool `json:"work_anywhere"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.SetDepartmentWorkAnywhere(r.Context(), p.CompanyID, p.AccountID, id, in.WorkAnywhere)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, item)
}

func (h *Handler) createDepartment(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in DepartmentInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.CreateDepartment(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, item)
}

func (h *Handler) listPositions(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.ListPositions(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createPosition(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in PositionInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.CreatePosition(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, item)
}

func (h *Handler) listShifts(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.ListShifts(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createShift(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in ShiftInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.CreateShift(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, item)
}

func (h *Handler) setShiftWorkDays(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id shift tidak valid.", nil)
		return
	}
	var in struct {
		WorkDays []int `json:"work_days"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.SetShiftWorkDays(r.Context(), p.CompanyID, p.AccountID, id, in.WorkDays)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, item)
}

func (h *Handler) listHolidays(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	year := 0
	if raw := strings.TrimSpace(r.URL.Query().Get("year")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			year = n
		}
	}
	items, err := h.svc.ListHolidays(r.Context(), p.CompanyID, year)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createHoliday(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in HolidayInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.CreateHoliday(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, item)
}

func (h *Handler) listLocations(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.ListLocations(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createLocation(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in LocationInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.CreateLocation(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, item)
}

var _ = uuid.Nil
