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

	"eraya-hr/backend/internal/approval"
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
		r.With(auth.Require("attendance", "create")).Post("/api/mobile/v1/attendance/break-start", h.breakStart)
		r.With(auth.Require("attendance", "create")).Post("/api/mobile/v1/attendance/break-end", h.breakEnd)
		r.With(auth.Require("attendance", "view")).Get("/api/mobile/v1/attendance/today", h.today)
		// Absensi wajah: daftar/lihat/hapus wajah sendiri; HR menghapus saat karyawan keluar.
		r.Get("/api/mobile/v1/me/face", h.myFace)
		r.Put("/api/mobile/v1/me/face", h.enrollFace)
		r.Delete("/api/mobile/v1/me/face", h.deleteMyFace)
		r.With(auth.Require("employees", "edit")).Delete("/api/v1/employees/{id}/face", h.deleteFace)
		r.With(auth.Require("employees", "view")).Get("/api/v1/attendance/faces", h.listFaces)
		// Pengaturan presensi per perusahaan (wajib wajah, ambang wajah).
		r.With(auth.Require("attendance", "view")).Get("/api/v1/attendance-settings", h.getSettings)
		r.With(auth.Require("attendance", "edit")).Put("/api/v1/attendance-settings", h.setSettings)
		// Live tracking: posisi berkala selama jam kerja; dilihat atasan/HR (attendance:approve).
		r.With(auth.Require("attendance", "create")).Post("/api/mobile/v1/attendance/location", h.recordLocation)
		r.With(auth.Require("attendance", "approve")).Get("/api/v1/attendance/live", h.live)
		// Live tracking F4: sesi mobile, titik rute, kunjungan klien, laporan, insentif.
		r.With(auth.Require("attendance", "create")).Post("/api/mobile/v1/tracking/sessions", h.startTracking)
		r.With(auth.Require("attendance", "create")).Patch("/api/mobile/v1/tracking/sessions/{id}", h.endTracking)
		r.With(auth.Require("attendance", "create")).Post("/api/mobile/v1/tracking/sessions/{id}/points", h.addTrackingPoints)
		r.Get("/api/mobile/v1/me/tracking/active", h.activeTracking)
		r.Get("/api/mobile/v1/me/tracking/visits", h.myVisits)
		r.With(auth.Require("attendance", "create")).Post("/api/mobile/v1/tracking/visits", h.startVisit)
		r.With(auth.Require("attendance", "create")).Post("/api/mobile/v1/tracking/visits/{id}/end", h.endVisit)
		r.With(auth.Require("tracking", "approve")).Get("/api/v1/tracking/live", h.liveTracking)
		r.With(auth.Require("tracking", "view")).Get("/api/v1/tracking/sessions", h.listTrackingSessions)
		r.With(auth.Require("tracking", "approve")).Get("/api/v1/tracking/sessions/{id}/route", h.trackingRoute)
		r.With(auth.Require("tracking", "view")).Get("/api/v1/tracking/reports", h.trackingReport)
		r.With(auth.Require("tracking", "view")).Get("/api/v1/tracking/settings", h.getTrackingSettings)
		r.With(auth.Require("tracking", "edit")).Put("/api/v1/tracking/settings", h.setTrackingSettings)
		r.With(auth.Require("attendance", "view")).Get("/api/mobile/v1/me/attendance", h.myHistory)
		// Web admin
		// Presensi semua orang, dengan lokasi GPS: attendance:view saja tidak cukup, karena peran karyawan memilikinya untuk presensinya sendiri.
		staff := r.With(auth.Require("attendance", "view"), seesAll)
		staff.Get("/api/v1/attendance", h.recap)
		staff.Get("/api/v1/attendance/export", h.export)
		staff.Get("/api/v1/attendance/report", h.report)
		r.With(auth.Require("attendance", "edit")).Post("/api/v1/attendance/import", h.importTable)
		r.With(auth.Require("attendance", "edit")).Post("/api/v1/attendance/import-device", h.importDevice)
		r.With(auth.Require("attendance", "view")).Get("/api/v1/dashboard/summary", h.summary)
		r.With(auth.Require("attendance", "view")).Get("/api/v1/attendance-corrections", h.listCorrections)
		// ESS "/me": karyawan dari token, cukup login
		r.Get("/api/mobile/v1/me/attendance-corrections", h.myCorrections)
		r.Post("/api/mobile/v1/me/attendance-corrections", h.createMyCorrection)
		r.Get("/api/mobile/v1/me/attendance-corrections/{id}", h.myCorrection)
		r.Post("/api/mobile/v1/me/attendance-corrections/{id}/cancel", h.cancelMyCorrection)
		r.Get("/api/mobile/v1/me/calendar", h.myCalendar)
		r.With(auth.Require("attendance", "edit")).Post("/api/v1/attendance-corrections", h.createCorrection)
		// Izin dicek di service: penyetuju tahap alur, atau attendance:approve bila tanpa alur.
		r.Post("/api/v1/attendance-corrections/{id}/approve", h.reviewCorrection(true))
		r.Post("/api/v1/attendance-corrections/{id}/reject", h.reviewCorrection(false))
		h.remoteRoutes(r)
		// Time tracker dasar
		r.With(auth.Require("attendance", "view")).Get("/api/v1/time-entries", h.listTimers)
		r.With(auth.Require("attendance", "create")).Post("/api/v1/time-entries", h.startTimer)
		r.With(auth.Require("attendance", "create")).Post("/api/v1/time-entries/{id}/stop", h.stopTimer)
	})
}

func writeErr(w http.ResponseWriter, err error) {
	var ie *InputError
	var ge *GeofenceError
	var ipe *IPError
	switch {
	case approval.WriteError(w, err):
	case errors.As(err, &ie):
		httpx.Error(w, http.StatusBadRequest, "HR-ATT-001", "Input tidak valid.", map[string]any{"fields": ie.Fields})
	case errors.As(err, &ipe):
		httpx.Error(w, http.StatusUnprocessableEntity, "HR-ATT-101", ipe.Error(), map[string]any{"location": ipe.LocationName})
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
	case errors.Is(err, ErrOnBreak):
		httpx.Error(w, http.StatusConflict, "HR-ATT-006", "Anda sedang istirahat. Selesaikan dulu istirahat sebelumnya.", nil)
	case errors.Is(err, ErrNoBreak):
		httpx.Error(w, http.StatusConflict, "HR-ATT-007", "Anda tidak sedang istirahat.", nil)
	case errors.Is(err, ErrMockLocation):
		httpx.Error(w, http.StatusUnprocessableEntity, "HR-ATT-008", "Lokasi palsu (fake GPS) terdeteksi. Matikan aplikasi lokasi palsu lalu coba lagi.", nil)
	case errors.Is(err, ErrFaceRequired):
		httpx.Error(w, http.StatusUnprocessableEntity, "HR-ATT-009", "Verifikasi wajah wajib. Perbarui aplikasi lalu coba lagi.", nil)
	case errors.Is(err, ErrFaceMismatch):
		httpx.Error(w, http.StatusUnprocessableEntity, "HR-ATT-010", "Wajah tidak cocok dengan data terdaftar. Coba lagi dengan cahaya cukup.", nil)
	case errors.Is(err, ErrFaceNotEnrolled):
		httpx.Error(w, http.StatusUnprocessableEntity, "HR-ATT-012", "Perusahaan mewajibkan verifikasi wajah. Daftarkan wajah Anda di aplikasi (Akun → Daftar wajah).", nil)
	case errors.Is(err, ErrNoConsent):
		httpx.Error(w, http.StatusBadRequest, "HR-ATT-011", "Persetujuan penggunaan data wajah wajib dicentang.", nil)
	case errors.Is(err, ErrDeviceMismatch):
		httpx.Error(w, http.StatusUnprocessableEntity, "HR-ATT-013", "Perangkat ini tidak terdaftar untuk karyawan ini. Minta HR mereset ikatan perangkat.", nil)
	case errors.Is(err, ErrTrackingActive):
		httpx.Error(w, http.StatusConflict, "HR-ATT-014", "Masih ada sesi live tracking aktif. Akhiri dulu sebelum memulai sesi baru.", nil)
	case errors.Is(err, ErrNoTrackingSession):
		httpx.Error(w, http.StatusConflict, "HR-ATT-015", "Mulai sesi live tracking terlebih dahulu.", nil)
	case errors.Is(err, ErrVisitOpen):
		httpx.Error(w, http.StatusConflict, "HR-ATT-016", "Masih ada kunjungan klien yang belum diakhiri.", nil)
	case errors.Is(err, ErrRemoteActive):
		httpx.Error(w, http.StatusConflict, "HR-ATT-018", "Pengajuan yang masih menunggu atau izinnya baru/belum berakhir tidak bisa dihapus. Tolak atau cabut dulu.", nil)
	case errors.Is(err, ErrRemoteOverlap):
		httpx.Error(w, http.StatusConflict, "HR-ATT-017", "Sudah ada pengajuan WFH/WFA yang menunggu atau disetujui di rentang tanggal itu.", nil)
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
	in.ClientIP = remoteIP(r)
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
	in.ClientIP = remoteIP(r)
	rec, err := h.svc.CheckOut(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, rec)
}

func (h *Handler) breakStart(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in BreakInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	b, err := h.svc.StartBreak(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, b)
}

func (h *Handler) breakEnd(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	b, err := h.svc.EndBreak(r.Context(), p.CompanyID, p.AccountID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, b)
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
	items, err := h.svc.MyHistory(r.Context(), p.CompanyID, p.AccountID, strings.TrimSpace(r.URL.Query().Get("month")),
		strings.TrimSpace(r.URL.Query().Get("from")), strings.TrimSpace(r.URL.Query().Get("to")))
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

// maySeeAll: boleh melihat data kehadiran orang lain.
func maySeeAll(p auth.Principal) bool {
	return p.Can("attendance", "approve") || p.Can("attendance", "edit") || p.Can("employees", "view")
}

func seesAll(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p, _ := auth.From(r.Context()); !maySeeAll(p) {
			httpx.Error(w, http.StatusForbidden, "HR-AUTH-004", "Anda tidak punya izin untuk aksi ini.", nil)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ownScope: id karyawan sendiri bila me, atau bila tanpa approve (dan bukan staf HR pemegang employees:view)
// sehingga hanya boleh melihat pengajuan milik sendiri; nil = semua karyawan.
func (h *Handler) ownScope(r *http.Request, p auth.Principal, me bool) (*uuid.UUID, error) {
	if !me && (p.Can("attendance", "approve") || p.Can("employees", "view")) {
		return nil, nil
	}
	id, err := h.svc.myEmployeeID(r.Context(), p.CompanyID, p.AccountID)
	if err != nil {
		return nil, err
	}
	return &id, nil
}

func (h *Handler) listCorrections(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	own, err := h.ownScope(r, p, false)
	if err != nil {
		writeErr(w, err)
		return
	}
	items, err := h.svc.ListCorrections(r.Context(), p.CompanyID, strings.TrimSpace(r.URL.Query().Get("status")), own)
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
		item, err := h.svc.ReviewCorrection(r.Context(), p.CompanyID, id, approval.ActorFrom(p, "attendance"), approve, in.Note)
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

func (h *Handler) recordLocation(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in LocationInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	if err := h.svc.RecordLocation(r.Context(), p.CompanyID, p.AccountID, in); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) live(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.Live(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) myFace(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	st, err := h.svc.FaceStatus(r.Context(), p.CompanyID, p.AccountID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, st)
}

func (h *Handler) enrollFace(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in FaceEnrollInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	if err := h.svc.EnrollFace(r.Context(), p.CompanyID, p.AccountID, in); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) deleteMyFace(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	if err := h.svc.DeleteMyFace(r.Context(), p.CompanyID, p.AccountID); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listFaces(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.ListFaces(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) deleteFace(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id tidak valid.", nil)
		return
	}
	if err := h.svc.DeleteFace(r.Context(), p.CompanyID, p.AccountID, id); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) getSettings(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	st, err := h.svc.GetSettings(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, st)
}

func (h *Handler) setSettings(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in Settings
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	st, err := h.svc.SetSettings(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, st)
}
