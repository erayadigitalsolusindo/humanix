package extapi

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/google/uuid"

	"eraya-hr/backend/internal/employee"
	"eraya-hr/backend/internal/platform/httpx"
)

// ---------- master organisasi (scope org.read) ----------

func (h *Handler) branches(w http.ResponseWriter, r *http.Request) {
	out, err := h.org.ListBranches(r.Context(), clientFrom(r.Context()).CompanyID)
	h.list200(w, out, err)
}

func (h *Handler) departments(w http.ResponseWriter, r *http.Request) {
	out, err := h.org.ListDepartments(r.Context(), clientFrom(r.Context()).CompanyID)
	h.list200(w, out, err)
}

func (h *Handler) positions(w http.ResponseWriter, r *http.Request) {
	out, err := h.org.ListPositions(r.Context(), clientFrom(r.Context()).CompanyID)
	h.list200(w, out, err)
}

func (h *Handler) shifts(w http.ResponseWriter, r *http.Request) {
	out, err := h.org.ListShifts(r.Context(), clientFrom(r.Context()).CompanyID)
	h.list200(w, out, err)
}

func (h *Handler) holidays(w http.ResponseWriter, r *http.Request) {
	year, ok := optYear(w, r)
	if !ok {
		return
	}
	out, err := h.org.ListHolidays(r.Context(), clientFrom(r.Context()).CompanyID, year)
	h.list200(w, out, err)
}

// ---------- cuti (scope leave.read) ----------

func (h *Handler) leaveTypes(w http.ResponseWriter, r *http.Request) {
	out, err := h.leave.ListTypes(r.Context(), clientFrom(r.Context()).CompanyID)
	h.list200(w, out, err)
}

var leaveStatuses = map[string]bool{"": true, "pending": true, "approved": true, "rejected": true, "cancelled": true}

func (h *Handler) leaveRequests(w http.ResponseWriter, r *http.Request) {
	c := clientFrom(r.Context())
	q := r.URL.Query()
	fields := map[string]string{}
	from, to := dateRange(q, fields, 92)
	if !leaveStatuses[q.Get("status")] {
		fields["status"] = "pending | approved | rejected | cancelled"
	}
	empID := optUUID(q, "employee_id", fields)
	page, limit := paging(q, 200, 500)
	if len(fields) > 0 {
		badFields(w, fields)
		return
	}
	out, err := h.leave.ListRange(r.Context(), c.CompanyID, from, to, empID, q.Get("status"), limit, (page-1)*limit)
	if err != nil {
		h.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": out, "page": page, "limit": limit, "has_more": len(out) == limit})
}

func (h *Handler) leaveBalances(w http.ResponseWriter, r *http.Request) {
	c := clientFrom(r.Context())
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	year, ok2 := optYear(w, r)
	if !ok2 {
		return
	}
	// Pastikan karyawan milik perusahaan ini; Balances sendiri tidak memeriksa.
	if _, err := h.emp.Get(r.Context(), c.CompanyID, id); errors.Is(err, employee.ErrNotFound) {
		httpx.Error(w, http.StatusNotFound, "HR-EXT-014", "Karyawan tidak ditemukan.", nil)
		return
	} else if err != nil {
		h.fail(w, err)
		return
	}
	out, err := h.leave.Balances(r.Context(), c.CompanyID, id, year)
	if err != nil {
		h.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"employee_id": id, "data": out})
}

// ---------- bantu ----------

func (h *Handler) list200(w http.ResponseWriter, out any, err error) {
	if err != nil {
		h.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": out})
}

func badFields(w http.ResponseWriter, fields map[string]string) {
	httpx.Error(w, http.StatusBadRequest, "HR-EXT-013", "Input tidak valid.", map[string]any{"fields": fields})
}

// dateRange membaca from/to wajib (YYYY-MM-DD) dengan rentang maks maxDays hari.
func dateRange(q url.Values, fields map[string]string, maxDays int) (string, string) {
	from, to := q.Get("from"), q.Get("to")
	df, errF := time.Parse(time.DateOnly, from)
	dt, errT := time.Parse(time.DateOnly, to)
	if errF != nil {
		fields["from"] = "format YYYY-MM-DD"
	}
	if errT != nil {
		fields["to"] = "format YYYY-MM-DD"
	}
	if errF == nil && errT == nil && (dt.Before(df) || dt.Sub(df) > time.Duration(maxDays-1)*24*time.Hour) {
		fields["to"] = "rentang 0–" + strconv.Itoa(maxDays) + " hari dari from"
	}
	return from, to
}

func optUUID(q url.Values, name string, fields map[string]string) *uuid.UUID {
	s := q.Get(name)
	if s == "" {
		return nil
	}
	id, err := uuid.Parse(s)
	if err != nil {
		fields[name] = "harus UUID"
		return nil
	}
	return &id
}

func paging(q url.Values, def, maxLimit int) (page, limit int) {
	page, _ = strconv.Atoi(q.Get("page"))
	limit, _ = strconv.Atoi(q.Get("limit"))
	page = max(page, 1)
	if limit < 1 || limit > maxLimit {
		limit = def
	}
	return page, limit
}

// optYear: ?year= opsional (0 = semua/bawaan).
func optYear(w http.ResponseWriter, r *http.Request) (int, bool) {
	y := r.URL.Query().Get("year")
	if y == "" {
		return 0, true
	}
	n, err := strconv.Atoi(y)
	if err != nil || n < 2000 || n > 2100 {
		badFields(w, map[string]string{"year": "tahun 2000–2100"})
		return 0, false
	}
	return n, true
}
