package attendance

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/employee"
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
		// Mobile / ESS
		r.With(auth.Require("attendance", "create")).Post("/api/mobile/v1/attendance/check-in", h.checkIn)
		r.With(auth.Require("attendance", "create")).Post("/api/mobile/v1/attendance/check-out", h.checkOut)
		r.With(auth.Require("attendance", "view")).Get("/api/mobile/v1/attendance/today", h.today)
		r.With(auth.Require("attendance", "view")).Get("/api/mobile/v1/me/attendance", h.myHistory)
		// Web admin
		r.With(auth.Require("attendance", "view")).Get("/api/v1/attendance", h.recap)
		r.With(auth.Require("attendance", "view")).Get("/api/v1/dashboard/summary", h.summary)
		r.With(auth.Require("attendance", "view")).Get("/api/v1/attendance-corrections", h.listCorrections)
		r.With(auth.Require("attendance", "edit")).Post("/api/v1/attendance-corrections", h.createCorrection)
		r.With(auth.Require("attendance", "approve")).Post("/api/v1/attendance-corrections/{id}/approve", h.reviewCorrection(true))
		r.With(auth.Require("attendance", "approve")).Post("/api/v1/attendance-corrections/{id}/reject", h.reviewCorrection(false))
		// Time tracker dasar
		r.With(auth.Require("attendance", "view")).Get("/api/v1/time-entries", h.listTimers)
		r.With(auth.Require("attendance", "create")).Post("/api/v1/time-entries", h.startTimer)
		r.With(auth.Require("attendance", "create")).Post("/api/v1/time-entries/{id}/stop", h.stopTimer)
	})
}

func writeErr(w http.ResponseWriter, err error) {
	var ie *InputError
	var ge *GeofenceError
	switch {
	case errors.As(err, &ie):
		httpx.Error(w, http.StatusBadRequest, "HR-ATT-001", "Input tidak valid.", map[string]any{"fields": ie.Fields})
	case errors.As(err, &ge):
		httpx.Error(w, http.StatusUnprocessableEntity, "HR-ATT-003", ge.Error(), map[string]any{
			"distance_m": ge.DistanceM, "radius_m": ge.RadiusM, "location": ge.LocationName,
		})
	case errors.Is(err, employee.ErrNotLinked):
		httpx.Error(w, http.StatusForbidden, "HR-EMP-004", "Akun Anda belum tertaut ke data karyawan. Hubungi admin HR.", nil)
	case errors.Is(err, ErrAlreadyCheckedIn):
		httpx.Error(w, http.StatusConflict, "HR-ATT-002", "Anda sudah presensi masuk hari ini.", nil)
	case errors.Is(err, ErrAlreadyCheckedOut):
		httpx.Error(w, http.StatusConflict, "HR-ATT-002", "Anda sudah presensi pulang hari ini.", nil)
	case errors.Is(err, ErrNotCheckedIn):
		httpx.Error(w, http.StatusConflict, "HR-ATT-002", "Belum ada presensi masuk hari ini.", nil)
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "HR-ATT-004", "Data tidak ditemukan.", nil)
	case errors.Is(err, ErrInvalidState):
		httpx.Error(w, http.StatusConflict, "HR-ATT-005", "Data sudah diproses sebelumnya.", nil)
	case errors.Is(err, ErrConflict):
		httpx.Error(w, http.StatusConflict, "HR-ATT-005", "Data sudah ada.", nil)
	default:
		slog.Error("attendance", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
	}
}

func (h *Handler) checkIn(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in PunchInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	rec, err := h.svc.CheckIn(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, rec)
}

func (h *Handler) checkOut(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in PunchInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	rec, err := h.svc.CheckOut(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, rec)
}

func (h *Handler) today(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	info, err := h.svc.Today(r.Context(), p.CompanyID, p.AccountID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, info)
}

func (h *Handler) myHistory(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.MyHistory(r.Context(), p.CompanyID, p.AccountID, strings.TrimSpace(r.URL.Query().Get("month")))
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) recap(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	q := r.URL.Query()
	f := RecapFilter{From: q.Get("from"), To: q.Get("to")}
	if raw := q.Get("employee_id"); raw != "" {
		if id, err := uuid.Parse(raw); err == nil {
			f.EmployeeID = &id
		}
	}
	if raw := q.Get("department_id"); raw != "" {
		if id, err := uuid.Parse(raw); err == nil {
			f.DepartmentID = &id
		}
	}
	if raw := q.Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			f.Limit = n
		}
	}
	items, err := h.svc.Recap(r.Context(), p.CompanyID, f)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) summary(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	sum, err := h.svc.Summary(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, sum)
}

func (h *Handler) listCorrections(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.ListCorrections(r.Context(), p.CompanyID, strings.TrimSpace(r.URL.Query().Get("status")))
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createCorrection(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in CorrectionInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.CreateCorrection(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, item)
}

type reviewInput struct {
	Note string `json:"note"`
}

func (h *Handler) reviewCorrection(approve bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := auth.From(r.Context())
		id, err := uuid.Parse(chi.URLParam(r, "id"))
		if err != nil {
			httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id koreksi tidak valid.", nil)
			return
		}
		var in reviewInput
		_ = httpx.Decode(r, &in) // body opsional
		item, err := h.svc.ReviewCorrection(r.Context(), p.CompanyID, p.AccountID, id, approve, in.Note)
		if err != nil {
			writeErr(w, err)
			return
		}
		httpx.JSON(w, http.StatusOK, item)
	}
}

type timerInput struct {
	Task     string     `json:"task"`
	Note     string     `json:"note"`
	TaskID   *uuid.UUID `json:"task_id"`
	ClientID *uuid.UUID `json:"client_id"`
}

func (h *Handler) startTimer(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in timerInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.StartTimer(r.Context(), p.CompanyID, p.AccountID, in.Task, in.Note, in.TaskID, in.ClientID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, item)
}

func (h *Handler) stopTimer(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id entri tidak valid.", nil)
		return
	}
	item, err := h.svc.StopTimer(r.Context(), p.CompanyID, p.AccountID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, item)
}

func (h *Handler) listTimers(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	all := p.Can("attendance", "edit") && r.URL.Query().Get("mine") != "1"
	items, err := h.svc.ListTimers(r.Context(), p.CompanyID, p.AccountID, all)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

var _ = time.Now
