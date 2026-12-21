// Package dashboard: ringkasan angka untuk dasbor HR.
package dashboard

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"eraya-hr/backend/internal/attendance"
	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/employee"
	"eraya-hr/backend/internal/leave"
	"eraya-hr/backend/internal/platform/httpx"
)

type Handler struct {
	att  *attendance.Service
	lv   *leave.Service
	emp  *employee.Service
	auth *auth.Service
}

func NewHandler(att *attendance.Service, lv *leave.Service, emp *employee.Service, authSvc *auth.Service) *Handler {
	return &Handler{att: att, lv: lv, emp: emp, auth: authSvc}
}

type summaryResponse struct {
	attendance.Summary
	PendingLeaveRequests int `json:"pending_leave_requests"`
	PendingCorrections   int `json:"pending_attendance_corrections"`
	PendingTotal         int `json:"pending_total"`
	// ExpiringContracts: kontrak berakhir ≤ 30 hari (hanya bila punya employees:view, selain itu kosong).
	ExpiringContracts []employee.ExpiringContract `json:"expiring_contracts"`
}

func (h *Handler) Routes(r chi.Router) {
	r.With(h.auth.Authenticate, auth.Require("attendance", "view")).Get("/api/v1/dashboard/summary", h.summary)
}

func (h *Handler) summary(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	attSum, err := h.att.Summary(r.Context(), p.CompanyID)
	if err != nil {
		slog.Error("dashboard summary", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
		return
	}
	leaveCount, err := h.lv.PendingCount(r.Context(), p.CompanyID)
	if err != nil {
		slog.Error("dashboard leave count", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
		return
	}
	corrCount, err := h.att.PendingCorrectionsCount(r.Context(), p.CompanyID)
	if err != nil {
		slog.Error("dashboard correction count", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
		return
	}
	expiring := []employee.ExpiringContract{}
	if p.Can("employees", "view") {
		if expiring, err = h.emp.ExpiringContracts(r.Context(), p.CompanyID, employee.ContractReminderDays); err != nil {
			slog.Error("dashboard expiring contracts", "err", err)
			httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
			return
		}
	}
	httpx.JSON(w, http.StatusOK, summaryResponse{
		ExpiringContracts:    expiring,
		Summary:              attSum,
		PendingLeaveRequests: leaveCount,
		PendingCorrections:   corrCount,
		PendingTotal:         leaveCount + corrCount,
	})
}

var _ = errors.New
