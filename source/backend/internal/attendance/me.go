package attendance

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/approval"
	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/org"
	"eraya-hr/backend/internal/platform/clock"
	"eraya-hr/backend/internal/platform/httpx"
)

// ---- ESS mobile "/me": koreksi presensi & kalender, karyawan dari token ----

func (s *Service) myEmployeeID(ctx context.Context, companyID, accountID uuid.UUID) (uuid.UUID, error) {
	ref, err := s.emp.ResolveForAccount(ctx, companyID, accountID)
	return ref.ID, err
}

func (s *Service) MyCorrections(ctx context.Context, companyID, accountID uuid.UUID) ([]Correction, error) {
	id, err := s.myEmployeeID(ctx, companyID, accountID)
	if err != nil {
		return nil, err
	}
	return s.ListCorrections(ctx, companyID, "", &id)
}

func (s *Service) CreateMyCorrection(ctx context.Context, companyID, accountID uuid.UUID, in CorrectionInput) (Correction, error) {
	id, err := s.myEmployeeID(ctx, companyID, accountID)
	if err != nil {
		return Correction{}, err
	}
	in.EmployeeID = id
	return s.CreateCorrection(ctx, companyID, accountID, in)
}

// MyCorrection detail koreksi milik sendiri, termasuk lampiran.
func (s *Service) MyCorrection(ctx context.Context, companyID, accountID, id uuid.UUID) (Correction, error) {
	empID, err := s.myEmployeeID(ctx, companyID, accountID)
	if err != nil {
		return Correction{}, err
	}
	var c Correction
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT `+correctionCols+`, COALESCE(c.attachment,'')
			FROM attendance_corrections c JOIN employees e ON e.id=c.employee_id WHERE c.company_id=$1 AND c.id=$2 AND c.employee_id=$3`, companyID, id, empID).
			Scan(&c.ID, &c.EmployeeID, &c.EmployeeName, &c.Date, &c.CheckInAt, &c.CheckOutAt, &c.Reason, &c.Status, &c.ReviewNote, &c.HasAttach, &c.CreatedAt, &c.Attachment)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	})
	return c, err
}

// CancelMyCorrection membatalkan koreksi pending milik sendiri; tahap approval pending ikut cancelled.
func (s *Service) CancelMyCorrection(ctx context.Context, companyID, accountID, id uuid.UUID) (Correction, error) {
	empID, err := s.myEmployeeID(ctx, companyID, accountID)
	if err != nil {
		return Correction{}, err
	}
	var c Correction
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var cur string
		err := tx.QueryRow(ctx, `SELECT status FROM attendance_corrections WHERE company_id=$1 AND id=$2 AND employee_id=$3 FOR UPDATE`, companyID, id, empID).Scan(&cur)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if cur != "pending" {
			return ErrInvalidState
		}
		if _, err := tx.Exec(ctx, `UPDATE attendance_corrections SET status='cancelled' WHERE company_id=$1 AND id=$2`, companyID, id); err != nil {
			return err
		}
		if err := approval.Cancel(ctx, tx, companyID, approval.TypeCorrection, id); err != nil {
			return err
		}
		if err := activity.Log(ctx, tx, companyID, &accountID, "attendance.correction.cancel", "attendance_correction", id.String(), map[string]any{"employee_id": empID}); err != nil {
			return err
		}
		c, err = scanCorrection(tx.QueryRow(ctx, `SELECT `+correctionCols+` FROM attendance_corrections c JOIN employees e ON e.id=c.employee_id WHERE c.company_id=$1 AND c.id=$2`, companyID, id))
		return err
	})
	return c, err
}

// CalendarDay status satu tanggal untuk kalender kehadiran karyawan.
type CalendarDay struct {
	Date        string `json:"date"`
	Kind        string `json:"kind"` // workday | weekend | holiday
	HolidayName string `json:"holiday_name,omitempty"`
	LeaveType   string `json:"leave_type,omitempty"` // cuti approved yang mencakup tanggal ini
}

// calendarDays menyusun hari dalam bulan; hari di luar workDays (hari kerja shift, ISO) = "weekend".
func calendarDays(first time.Time, workDays []int, holidays, leaves map[string]string) []CalendarDay {
	out := []CalendarDay{}
	for d := first; d.Month() == first.Month(); d = d.AddDate(0, 0, 1) {
		k := d.Format("2006-01-02")
		day := CalendarDay{Date: k, Kind: "workday", LeaveType: leaves[k]}
		if name, ok := holidays[k]; ok {
			day.Kind, day.HolidayName = "holiday", name
		} else if !org.IsWorkday(workDays, d) {
			day.Kind = "weekend"
		}
		out = append(out, day)
	}
	return out
}

func (s *Service) MyCalendar(ctx context.Context, companyID, accountID uuid.UUID, month string) ([]CalendarDay, string, error) {
	if month == "" {
		month = clock.Now().In(clock.Jakarta()).Format("2006-01")
	}
	first, err := time.Parse("2006-01", month)
	if err != nil {
		return nil, "", &InputError{Fields: map[string]string{"month": "format YYYY-MM"}}
	}
	last := first.AddDate(0, 1, -1)
	empID, err := s.myEmployeeID(ctx, companyID, accountID)
	if err != nil {
		return nil, "", err
	}
	holidays, leaves := map[string]string{}, map[string]string{}
	var workDays []int
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT sh.work_days FROM employees e LEFT JOIN shifts sh ON sh.id=e.shift_id WHERE e.company_id=$1 AND e.id=$2`, companyID, empID).Scan(&workDays); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT to_char(date,'YYYY-MM-DD'), name FROM holidays WHERE company_id=$1 AND date BETWEEN $2::date AND $3::date`, companyID, first, last)
		if err != nil {
			return err
		}
		for rows.Next() {
			var d, n string
			if err := rows.Scan(&d, &n); err != nil {
				rows.Close()
				return err
			}
			holidays[d] = n
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		rows, err = tx.Query(ctx, `SELECT to_char(g::date,'YYYY-MM-DD'), lt.name FROM leave_requests r JOIN leave_types lt ON lt.id=r.leave_type_id
			CROSS JOIN LATERAL generate_series(GREATEST(r.start_date,$3::date), LEAST(r.end_date,$4::date), interval '1 day') g
			WHERE r.company_id=$1 AND r.employee_id=$2 AND r.status='approved' AND r.start_date <= $4::date AND r.end_date >= $3::date`, companyID, empID, first, last)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var d, n string
			if err := rows.Scan(&d, &n); err != nil {
				return err
			}
			leaves[d] = n
		}
		return rows.Err()
	})
	if err != nil {
		return nil, "", err
	}
	return calendarDays(first, workDays, holidays, leaves), month, nil
}

// ---- HTTP ----

func (h *Handler) myCorrections(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.MyCorrections(r.Context(), p.CompanyID, p.AccountID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createMyCorrection(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in CorrectionInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid (lampiran maks 700 KB).", nil)
		return
	}
	item, err := h.svc.CreateMyCorrection(r.Context(), p.CompanyID, p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, item)
}

func (h *Handler) myCorrection(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id koreksi tidak valid.", nil)
		return
	}
	item, err := h.svc.MyCorrection(r.Context(), p.CompanyID, p.AccountID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, item)
}

func (h *Handler) cancelMyCorrection(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id koreksi tidak valid.", nil)
		return
	}
	item, err := h.svc.CancelMyCorrection(r.Context(), p.CompanyID, p.AccountID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, item)
}

func (h *Handler) myCalendar(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	days, month, err := h.svc.MyCalendar(r.Context(), p.CompanyID, p.AccountID, strings.TrimSpace(r.URL.Query().Get("month")))
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"month": month, "days": days})
}
