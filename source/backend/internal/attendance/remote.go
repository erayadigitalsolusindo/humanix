package attendance

// Pengajuan WFH / WFA berbatas tanggal: izin presensi di luar radius untuk rentang yang disetujui,
// terlepas dari izin work_anywhere karyawan/departemen.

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
	"eraya-hr/backend/internal/employee"
	"eraya-hr/backend/internal/notification"
	"eraya-hr/backend/internal/platform/clock"
	"eraya-hr/backend/internal/platform/httpx"
	"eraya-hr/backend/internal/platform/validate"
)

const (
	remotePageSize = 50
	remoteMaxDays  = 366
	remotePurgeMax = 5000 // baris per panggilan hapus massal, supaya kunci tabel tetap singkat
)

var (
	ErrRemoteOverlap = errors.New("rentang tanggal bentrok dengan pengajuan WFH/WFA lain")
	ErrRemoteActive  = errors.New("pengajuan WFH/WFA masih berjalan")
)

type RemoteWork struct {
	ID             uuid.UUID `json:"id"`
	EmployeeID     uuid.UUID `json:"employee_id"`
	EmployeeName   string    `json:"employee_name"`
	DepartmentName string    `json:"department_name"`
	Kind           string    `json:"kind"` // wfh | wfa
	StartDate      string    `json:"start_date"`
	EndDate        string    `json:"end_date"`
	Reason         string    `json:"reason"`
	Status         string    `json:"status"`
	ReviewNote     string    `json:"review_note,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
}

type RemoteWorkInput struct {
	EmployeeID uuid.UUID `json:"employee_id"`
	Kind       string    `json:"kind"`
	StartDate  string    `json:"start_date"`
	EndDate    string    `json:"end_date"`
	Reason     string    `json:"reason"`
}

// RemoteFilter: Before = id baris terakhir halaman sebelumnya; EmployeeID membatasi ke satu karyawan.
type RemoteFilter struct {
	Status, Search string
	Before         *uuid.UUID
	EmployeeID     *uuid.UUID
}

const remoteSelect = `SELECT r.id, r.employee_id, e.name, COALESCE(d.name,''), r.kind, to_char(r.start_date,'YYYY-MM-DD'), to_char(r.end_date,'YYYY-MM-DD'),
	r.reason, r.status, COALESCE(r.review_note,''), r.created_at
	FROM remote_work_requests r JOIN employees e ON e.id=r.employee_id LEFT JOIN departments d ON d.id=e.department_id `

func scanRemote(row pgx.CollectableRow) (RemoteWork, error) {
	var x RemoteWork
	return x, row.Scan(&x.ID, &x.EmployeeID, &x.EmployeeName, &x.DepartmentName, &x.Kind, &x.StartDate, &x.EndDate, &x.Reason, &x.Status, &x.ReviewNote, &x.CreatedAt)
}

func getRemoteTx(ctx context.Context, tx pgx.Tx, companyID, id uuid.UUID) (RemoteWork, error) {
	rows, err := tx.Query(ctx, remoteSelect+`WHERE r.company_id=$1 AND r.id=$2`, companyID, id)
	if err != nil {
		return RemoteWork{}, err
	}
	x, err := pgx.CollectExactlyOneRow(rows, scanRemote)
	if errors.Is(err, pgx.ErrNoRows) {
		return x, ErrNotFound
	}
	return x, err
}

// canWorkAnywhere: izin tetap (karyawan/departemen) atau pengajuan WFH/WFA disetujui yang mencakup from..to.
func (s *Service) canWorkAnywhere(ctx context.Context, companyID uuid.UUID, ref employee.EmployeeRef, from, to string) (bool, error) {
	if ref.WorkAnywhere {
		return true, nil
	}
	var ok bool
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM remote_work_requests
			WHERE company_id=$1 AND employee_id=$2 AND status='approved' AND end_date >= $3::date AND start_date <= $4::date)`,
			companyID, ref.ID, from, to).Scan(&ok)
	})
	return ok, err
}

func (in *RemoteWorkInput) check(today string) validate.Errors {
	in.Reason = strings.TrimSpace(in.Reason)
	e := validate.Errors{}
	if in.Kind != "wfh" && in.Kind != "wfa" {
		e.Add("kind", "pilih wfh atau wfa")
	}
	validate.Required(e, "reason", in.Reason)
	validate.MaxLen(e, "reason", in.Reason, 500)
	start, err1 := time.Parse(time.DateOnly, in.StartDate)
	end, err2 := time.Parse(time.DateOnly, in.EndDate)
	if err1 != nil {
		e.Add("start_date", "format YYYY-MM-DD")
	} else if in.StartDate < today {
		e.Add("start_date", "tidak boleh sebelum hari ini")
	}
	if err2 != nil {
		e.Add("end_date", "format YYYY-MM-DD")
	} else if err1 == nil && end.Before(start) {
		e.Add("end_date", "tidak boleh sebelum tanggal mulai")
	} else if err1 == nil && end.Sub(start) >= remoteMaxDays*24*time.Hour {
		e.Add("end_date", "maksimal 366 hari per pengajuan")
	}
	return e
}

func (s *Service) CreateRemoteWork(ctx context.Context, companyID, accountID uuid.UUID, in RemoteWorkInput) (RemoteWork, error) {
	if e := in.check(clock.DateIn(clock.Now(), clock.Jakarta())); !e.OK() {
		return RemoteWork{}, &InputError{Fields: e}
	}
	var out RemoteWork
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		// Kunci baris karyawan: dua pengajuan bersamaan tidak lolos cek bentrok.
		err := tx.QueryRow(ctx, `SELECT id FROM employees WHERE company_id=$1 AND id=$2 AND status='active' FOR NO KEY UPDATE`, companyID, in.EmployeeID).Scan(new(uuid.UUID))
		if errors.Is(err, pgx.ErrNoRows) {
			return &InputError{Fields: map[string]string{"employee_id": "karyawan aktif tidak ditemukan"}}
		}
		if err != nil {
			return err
		}
		var overlap bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM remote_work_requests
			WHERE company_id=$1 AND employee_id=$2 AND status IN ('pending','approved') AND end_date >= $3::date AND start_date <= $4::date)`,
			companyID, in.EmployeeID, in.StartDate, in.EndDate).Scan(&overlap); err != nil {
			return err
		}
		if overlap {
			return ErrRemoteOverlap
		}
		var id uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO remote_work_requests (company_id, employee_id, kind, start_date, end_date, reason, requested_by)
			VALUES ($1,$2,$3,$4::date,$5::date,$6,$7) RETURNING id`, companyID, in.EmployeeID, in.Kind, in.StartDate, in.EndDate, in.Reason, accountID).Scan(&id); err != nil {
			return err
		}
		summary := strings.ToUpper(in.Kind) + " " + in.StartDate + " s.d. " + in.EndDate + ": " + in.Reason
		if err := approval.Start(ctx, tx, companyID, approval.TypeRemoteWork, id, in.EmployeeID, summary); err != nil {
			return err
		}
		if err := activity.Log(ctx, tx, companyID, &accountID, "attendance.remote_work.create", "remote_work", id.String(),
			map[string]any{"employee_id": in.EmployeeID, "kind": in.Kind, "start_date": in.StartDate, "end_date": in.EndDate}); err != nil {
			return err
		}
		out, err = getRemoteTx(ctx, tx, companyID, id)
		return err
	})
	return out, err
}

// ListRemoteWork mengembalikan satu halaman, terbaru dulu; more = masih ada halaman berikutnya.
func (s *Service) ListRemoteWork(ctx context.Context, companyID uuid.UUID, f RemoteFilter) (items []RemoteWork, more bool, err error) {
	where, args := `WHERE r.company_id=$1`, []any{companyID}
	add := func(cond string, v any) {
		args = append(args, v)
		where += strings.ReplaceAll(cond, "?", "$"+itoa(len(args)))
	}
	if f.Status != "" {
		add(` AND r.status=?`, f.Status)
	}
	if f.EmployeeID != nil {
		add(` AND r.employee_id=?`, *f.EmployeeID)
	}
	if f.Search != "" {
		// Array, bukan join: karyawan yang cocok dicari dulu, lalu pengajuannya lewat indeks karyawan.
		add(` AND r.employee_id = ANY(ARRAY(SELECT x.id FROM employees x WHERE x.company_id=$1 AND strpos(lower(x.name), lower(?)) > 0))`, f.Search)
	}
	if f.Before != nil {
		add(` AND (r.created_at, r.id) < (SELECT b.created_at, b.id FROM remote_work_requests b WHERE b.company_id=$1 AND b.id=?)`, *f.Before)
	}
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, remoteSelect+where+` ORDER BY r.created_at DESC, r.id DESC LIMIT `+itoa(remotePageSize+1), args...)
		if err != nil {
			return err
		}
		items, err = pgx.CollectRows(rows, scanRemote)
		return err
	})
	if len(items) > remotePageSize {
		items, more = items[:remotePageSize], true
	}
	return items, more, err
}

func (s *Service) ReviewRemoteWork(ctx context.Context, companyID, id uuid.UUID, a approval.Actor, approve bool, note string) (RemoteWork, error) {
	status := "rejected"
	if approve {
		status = "approved"
	}
	var out RemoteWork
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var cur string
		err := tx.QueryRow(ctx, `SELECT status FROM remote_work_requests WHERE company_id=$1 AND id=$2 FOR UPDATE`, companyID, id).Scan(&cur)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if cur != "pending" {
			return ErrInvalidState
		}
		done, err := approval.Decide(ctx, tx, companyID, a, approval.TypeRemoteWork, id, approve, note)
		if err != nil {
			return err
		}
		if done {
			if _, err := tx.Exec(ctx, `UPDATE remote_work_requests SET status=$3, reviewed_by=$4, reviewed_at=now(), review_note=NULLIF($5,'') WHERE company_id=$1 AND id=$2`,
				companyID, id, status, a.AccountID, strings.TrimSpace(note)); err != nil {
				return err
			}
			if err := activity.Log(ctx, tx, companyID, &a.AccountID, "attendance.remote_work."+status, "remote_work", id.String(), map[string]any{}); err != nil {
				return err
			}
		}
		out, err = getRemoteTx(ctx, tx, companyID, id)
		return err
	})
	return out, err
}

// CancelRemoteWork: own != nil = karyawan menarik pengajuannya sendiri yang masih pending;
// own nil = HR membatalkan, termasuk mencabut izin disetujui yang belum berakhir.
func (s *Service) CancelRemoteWork(ctx context.Context, companyID, accountID, id uuid.UUID, own *uuid.UUID) (RemoteWork, error) {
	var out RemoteWork
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var cur, end string
		var empAccount *uuid.UUID
		err := tx.QueryRow(ctx, `SELECT r.status, to_char(r.end_date,'YYYY-MM-DD'), e.account_id FROM remote_work_requests r JOIN employees e ON e.id=r.employee_id
			WHERE r.company_id=$1 AND r.id=$2 AND ($3::uuid IS NULL OR r.employee_id=$3) FOR UPDATE OF r`, companyID, id, own).Scan(&cur, &end, &empAccount)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		revoke := own == nil && cur == "approved" && end >= clock.DateIn(clock.Now(), clock.Jakarta())
		if cur != "pending" && !revoke {
			return ErrInvalidState
		}
		if _, err := tx.Exec(ctx, `UPDATE remote_work_requests SET status='cancelled' WHERE company_id=$1 AND id=$2`, companyID, id); err != nil {
			return err
		}
		if err := approval.Cancel(ctx, tx, companyID, approval.TypeRemoteWork, id); err != nil {
			return err
		}
		if err := activity.Log(ctx, tx, companyID, &accountID, "attendance.remote_work.cancel", "remote_work", id.String(), map[string]any{"previous_status": cur}); err != nil {
			return err
		}
		if out, err = getRemoteTx(ctx, tx, companyID, id); err != nil {
			return err
		}
		if own == nil && empAccount != nil {
			return notification.Create(ctx, tx, companyID, []uuid.UUID{*empAccount}, "attendance.remote_work.cancelled", "WFH / WFA dibatalkan HR",
				strings.ToUpper(out.Kind)+" "+out.StartDate+" s.d. "+out.EndDate, "/attendance")
		}
		return nil
	})
	return out, err
}

// remoteFinished: pengajuan yang boleh dihapus. Izin disetujui ditunggu sampai lewat satu hari ($2 = hari ini)
// karena shift malam masih memakainya untuk presensi pulang esok harinya.
const remoteFinished = `(status IN ('rejected','cancelled') OR (status='approved' AND end_date < $2::date - 1))`

// DeleteRemoteWork menghapus satu pengajuan yang sudah selesai beserta tahap approval-nya. Catatan presensi tidak berubah.
func (s *Service) DeleteRemoteWork(ctx context.Context, companyID, accountID, id uuid.UUID) error {
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		x, err := getRemoteTx(ctx, tx, companyID, id)
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `DELETE FROM remote_work_requests WHERE company_id=$1 AND id=$3 AND `+remoteFinished,
			companyID, clock.DateIn(clock.Now(), clock.Jakarta()), id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrRemoteActive
		}
		if _, err := tx.Exec(ctx, `DELETE FROM approval_steps WHERE company_id=$1 AND request_type=$2 AND request_id=$3`, companyID, approval.TypeRemoteWork, id); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "attendance.remote_work.delete", "remote_work", id.String(),
			map[string]any{"employee_id": x.EmployeeID, "kind": x.Kind, "start_date": x.StartDate, "end_date": x.EndDate, "status": x.Status})
	})
}

// PurgeRemoteWork menghapus sekelompok pengajuan selesai yang berakhir sebelum tanggal before; more = panggil lagi.
func (s *Service) PurgeRemoteWork(ctx context.Context, companyID, accountID uuid.UUID, before string) (deleted int, more bool, err error) {
	today := clock.DateIn(clock.Now(), clock.Jakarta())
	if _, err := time.Parse(time.DateOnly, before); err != nil || before > today {
		return 0, false, &InputError{Fields: map[string]string{"before": "format YYYY-MM-DD, paling lambat hari ini"}}
	}
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `WITH gone AS (
				DELETE FROM remote_work_requests WHERE company_id=$1 AND id = ANY(ARRAY(
					SELECT id FROM remote_work_requests WHERE company_id=$1 AND end_date < $3::date AND `+remoteFinished+`
					LIMIT $5 FOR UPDATE SKIP LOCKED)) RETURNING id
			), steps AS (
				DELETE FROM approval_steps a USING gone WHERE a.company_id=$1 AND a.request_type=$4 AND a.request_id=gone.id
			) SELECT count(*) FROM gone`, companyID, today, before, approval.TypeRemoteWork, remotePurgeMax).Scan(&deleted); err != nil {
			return err
		}
		if deleted == 0 {
			return nil
		}
		return activity.Log(ctx, tx, companyID, &accountID, "attendance.remote_work.purge", "remote_work", "", map[string]any{"before": before, "deleted": deleted})
	})
	return deleted, deleted == remotePurgeMax, err
}

// ---- HTTP ----

func (h *Handler) remoteRoutes(r chi.Router) {
	r.With(auth.Require("attendance", "view")).Get("/api/v1/remote-work-requests", h.listRemote(false))
	r.With(auth.Require("attendance", "edit")).Post("/api/v1/remote-work-requests", h.createRemote(false))
	// Izin approve/reject dicek di service: penyetuju tahap alur, atau attendance:approve bila tanpa alur.
	r.Post("/api/v1/remote-work-requests/{id}/approve", h.reviewRemote(true))
	r.Post("/api/v1/remote-work-requests/{id}/reject", h.reviewRemote(false))
	r.With(auth.Require("attendance", "approve")).Post("/api/v1/remote-work-requests/{id}/cancel", h.cancelRemote(false))
	r.With(auth.Require("attendance", "delete")).Delete("/api/v1/remote-work-requests/{id}", h.deleteRemote)
	r.With(auth.Require("attendance", "delete")).Delete("/api/v1/remote-work-requests", h.purgeRemote)
	// ESS "/me": karyawan dari token, cukup login.
	r.Get("/api/mobile/v1/me/remote-work-requests", h.listRemote(true))
	r.Post("/api/mobile/v1/me/remote-work-requests", h.createRemote(true))
	r.Post("/api/mobile/v1/me/remote-work-requests/{id}/cancel", h.cancelRemote(true))
}

func (h *Handler) listRemote(me bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := auth.From(r.Context())
		q := r.URL.Query()
		f := RemoteFilter{Status: strings.TrimSpace(q.Get("status")), Search: strings.TrimSpace(q.Get("search"))}
		if raw := q.Get("before"); raw != "" {
			id, err := uuid.Parse(raw)
			if err != nil {
				httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "before tidak valid.", nil)
				return
			}
			f.Before = &id
		}
		var err error
		if f.EmployeeID, err = h.ownScope(r, p, me); err != nil {
			writeErr(w, err)
			return
		}
		items, more, err := h.svc.ListRemoteWork(r.Context(), p.CompanyID, f)
		if err != nil {
			writeErr(w, err)
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"items": items, "has_more": more})
	}
}

func (h *Handler) createRemote(me bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := auth.From(r.Context())
		var in RemoteWorkInput
		if err := httpx.Decode(r, &in); err != nil {
			httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
			return
		}
		if me {
			id, err := h.svc.myEmployeeID(r.Context(), p.CompanyID, p.AccountID)
			if err != nil {
				writeErr(w, err)
				return
			}
			in.EmployeeID = id
		}
		item, err := h.svc.CreateRemoteWork(r.Context(), p.CompanyID, p.AccountID, in)
		if err != nil {
			writeErr(w, err)
			return
		}
		httpx.JSON(w, http.StatusCreated, item)
	}
}

func (h *Handler) reviewRemote(approve bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := auth.From(r.Context())
		id, err := uuid.Parse(chi.URLParam(r, "id"))
		if err != nil {
			httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id pengajuan tidak valid.", nil)
			return
		}
		var in reviewInput
		_ = httpx.Decode(r, &in) // body opsional
		item, err := h.svc.ReviewRemoteWork(r.Context(), p.CompanyID, id, approval.ActorFrom(p, "attendance"), approve, in.Note)
		if err != nil {
			writeErr(w, err)
			return
		}
		httpx.JSON(w, http.StatusOK, item)
	}
}

func (h *Handler) deleteRemote(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id pengajuan tidak valid.", nil)
		return
	}
	if err := h.svc.DeleteRemoteWork(r.Context(), p.CompanyID, p.AccountID, id); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) purgeRemote(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	n, more, err := h.svc.PurgeRemoteWork(r.Context(), p.CompanyID, p.AccountID, r.URL.Query().Get("before"))
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"deleted": n, "has_more": more})
}

func (h *Handler) cancelRemote(me bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := auth.From(r.Context())
		id, err := uuid.Parse(chi.URLParam(r, "id"))
		if err != nil {
			httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id pengajuan tidak valid.", nil)
			return
		}
		var own *uuid.UUID
		if me {
			emp, err := h.svc.myEmployeeID(r.Context(), p.CompanyID, p.AccountID)
			if err != nil {
				writeErr(w, err)
				return
			}
			own = &emp
		}
		item, err := h.svc.CancelRemoteWork(r.Context(), p.CompanyID, p.AccountID, id, own)
		if err != nil {
			writeErr(w, err)
			return
		}
		httpx.JSON(w, http.StatusOK, item)
	}
}
