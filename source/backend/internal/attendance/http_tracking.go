package attendance

import (
	"encoding/csv"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/platform/httpx"
)

func trackingIDParam(r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	return id, err == nil
}

func (h *Handler) startTracking(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	sess, err := h.svc.StartTrackingSession(r.Context(), p.CompanyID, p.AccountID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, sess)
}

func (h *Handler) endTracking(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := trackingIDParam(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id sesi tidak valid.", nil)
		return
	}
	sess, err := h.svc.EndTrackingSession(r.Context(), p.CompanyID, p.AccountID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, sess)
}

func (h *Handler) activeTracking(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	sess, err := h.svc.ActiveTrackingSession(r.Context(), p.CompanyID, p.AccountID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"session": sess})
}

func (h *Handler) addTrackingPoints(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := trackingIDParam(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id sesi tidak valid.", nil)
		return
	}
	var in TrackingPointsInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	inserted, distance, err := h.svc.AddTrackingPoints(r.Context(), p.CompanyID, p.AccountID, id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"inserted": inserted, "distance_m": distance})
}

func (h *Handler) startVisit(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in VisitInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.StartVisit(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, item)
}

func (h *Handler) endVisit(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := trackingIDParam(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id kunjungan tidak valid.", nil)
		return
	}
	var in VisitEndInput
	if err := httpx.Decode(r, &in); err != nil && !errors.Is(err, io.EOF) {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	item, err := h.svc.EndVisit(r.Context(), p.CompanyID, p.AccountID, id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, item)
}

func (h *Handler) myVisits(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var sessionID *uuid.UUID
	if raw := strings.TrimSpace(r.URL.Query().Get("session_id")); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id sesi tidak valid.", nil)
			return
		}
		sessionID = &id
	}
	items, err := h.svc.MyVisits(r.Context(), p.CompanyID, p.AccountID, sessionID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) liveTracking(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.LiveTracking(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func trackingEmployeeFilter(r *http.Request) *uuid.UUID {
	raw := strings.TrimSpace(r.URL.Query().Get("employee_id"))
	if raw == "" {
		return nil
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return nil
	}
	return &id
}

func (h *Handler) listTrackingSessions(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	q := r.URL.Query()
	items, err := h.svc.ListTrackingSessions(r.Context(), p.CompanyID, q.Get("from"), q.Get("to"), trackingEmployeeFilter(r))
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) trackingRoute(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := trackingIDParam(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id sesi tidak valid.", nil)
		return
	}
	route, err := h.svc.TrackingRoute(r.Context(), p.CompanyID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, route)
}

func (h *Handler) trackingReport(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	q := r.URL.Query()
	from, to, items, err := h.svc.TrackingReport(r.Context(), p.CompanyID, q.Get("from"), q.Get("to"), trackingEmployeeFilter(r))
	if err != nil {
		writeErr(w, err)
		return
	}
	if strings.ToLower(strings.TrimSpace(q.Get("format"))) == "csv" {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="laporan-live-tracking-`+from+`-`+to+`.csv"`)
		w.WriteHeader(http.StatusOK)
		cw := csv.NewWriter(w)
		_ = cw.Write([]string{"nama", "sesi", "durasi_menit", "jarak_km", "titik", "kunjungan", "durasi_kunjungan_menit"})
		for _, it := range items {
			km := it.DistanceM / 1000
			_ = cw.Write([]string{
				it.EmployeeName,
				itoa(it.Sessions),
				itoa(it.DurationMin),
				strconv.FormatFloat(km, 'f', 2, 64),
				itoa(it.Points),
				itoa(it.Visits),
				itoa(it.VisitMinutes),
			})
		}
		cw.Flush()
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"from": from, "to": to, "items": items})
}

func (h *Handler) getTrackingSettings(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	st, err := h.svc.GetTrackingSettings(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, st)
}

func (h *Handler) setTrackingSettings(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in TrackingSettings
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	st, err := h.svc.SetTrackingSettings(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, st)
}
