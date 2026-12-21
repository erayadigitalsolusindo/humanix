// Package notification: pusat notifikasi in-app per akun (web & mobile).
// Notifikasi dibuat di transaksi aksi pemicunya lewat Create; pengiriman push (FCM/APNs)
// belum ada dan bisa ditambahkan di atas data ini.
package notification

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/httpx"
)

var ErrNotFound = errors.New("notifikasi tidak ditemukan")

type Notification struct {
	ID        uuid.UUID  `json:"id"`
	Kind      string     `json:"kind"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	Link      string     `json:"link"`
	ReadAt    *time.Time `json:"read_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

// Create menyisipkan notifikasi untuk semua akun penerima (duplikat & uuid.Nil diabaikan).
// Dipanggil di dalam transaksi yang sama dengan aksi pemicunya.
func Create(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, accountIDs []uuid.UUID, kind, title, body, link string) error {
	seen := map[uuid.UUID]bool{}
	for _, acc := range accountIDs {
		if acc == uuid.Nil || seen[acc] {
			continue
		}
		seen[acc] = true
		if _, err := tx.Exec(ctx, `INSERT INTO notifications (company_id, account_id, kind, title, body, link) VALUES ($1,$2,$3,$4,$5,$6)`,
			companyID, acc, kind, title, body, link); err != nil {
			return err
		}
	}
	return nil
}

type Service struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// List mengembalikan notifikasi milik akun (terbaru dulu, maks limit) dan jumlah belum dibaca.
func (s *Service) List(ctx context.Context, companyID, accountID uuid.UUID, unreadOnly bool, limit int) ([]Notification, int, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	out := []Notification{}
	unread := 0
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE company_id=$1 AND account_id=$2 AND read_at IS NULL`,
			companyID, accountID).Scan(&unread); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT id, kind, title, body, link, read_at, created_at FROM notifications
			WHERE company_id=$1 AND account_id=$2 AND ($3=false OR read_at IS NULL)
			ORDER BY created_at DESC, id DESC LIMIT $4`, companyID, accountID, unreadOnly, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var n Notification
			if err := rows.Scan(&n.ID, &n.Kind, &n.Title, &n.Body, &n.Link, &n.ReadAt, &n.CreatedAt); err != nil {
				return err
			}
			out = append(out, n)
		}
		return rows.Err()
	})
	return out, unread, err
}

// MarkRead menandai satu notifikasi milik akun sebagai terbaca (idempoten).
func (s *Service) MarkRead(ctx context.Context, companyID, accountID, id uuid.UUID) error {
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM notifications WHERE company_id=$1 AND account_id=$2 AND id=$3)`,
			companyID, accountID, id).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
		_, err := tx.Exec(ctx, `UPDATE notifications SET read_at=now() WHERE company_id=$1 AND account_id=$2 AND id=$3 AND read_at IS NULL`,
			companyID, accountID, id)
		return err
	})
}

// MarkAllRead menandai semua notifikasi belum dibaca milik akun.
func (s *Service) MarkAllRead(ctx context.Context, companyID, accountID uuid.UUID) (int64, error) {
	var n int64
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE notifications SET read_at=now() WHERE company_id=$1 AND account_id=$2 AND read_at IS NULL`,
			companyID, accountID)
		n = tag.RowsAffected()
		return err
	})
	return n, err
}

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
		r.Get("/api/v1/notifications", h.list)
		r.Post("/api/v1/notifications/read-all", h.readAll)
		r.Post("/api/v1/notifications/{id}/read", h.read)
		r.Get("/api/mobile/v1/me/notifications", h.list)
		r.Post("/api/mobile/v1/me/notifications/read-all", h.readAll)
		r.Post("/api/mobile/v1/me/notifications/{id}/read", h.read)
	})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	unreadOnly := r.URL.Query().Get("unread") == "true"
	items, unread, err := h.svc.List(r.Context(), p.CompanyID, p.AccountID, unreadOnly, 100)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items, "unread": unread})
}

func (h *Handler) read(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id notifikasi tidak valid.", nil)
		return
	}
	if err := h.svc.MarkRead(r.Context(), p.CompanyID, p.AccountID, id); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) readAll(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	n, err := h.svc.MarkAllRead(r.Context(), p.CompanyID, p.AccountID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"marked": n})
}

func writeErr(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrNotFound) {
		httpx.Error(w, http.StatusNotFound, "HR-NOT-001", "Notifikasi tidak ditemukan.", nil)
		return
	}
	slog.Error("notification", "err", err)
	httpx.Error(w, http.StatusInternalServerError, "HR-INT-001", "Terjadi kesalahan pada server.", nil)
}
