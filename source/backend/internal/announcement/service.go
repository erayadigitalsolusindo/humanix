package announcement

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/clock"
)

type Service struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

const cols = `id, title, body, to_char(starts_on,'YYYY-MM-DD'), to_char(ends_on,'YYYY-MM-DD'), is_active, created_at, updated_at`

func scan(row pgx.Row) (Announcement, error) {
	var a Announcement
	err := row.Scan(&a.ID, &a.Title, &a.Body, &a.StartsOn, &a.EndsOn, &a.IsActive, &a.CreatedAt, &a.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, ErrNotFound
	}
	return a, err
}

// List: activeOnly=true hanya pengumuman aktif yang berlaku hari ini (WIB).
func (s *Service) List(ctx context.Context, companyID uuid.UUID, activeOnly bool) ([]Announcement, error) {
	out := []Announcement{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+cols+` FROM announcements WHERE company_id=$1
			AND (NOT $2 OR (is_active AND (starts_on IS NULL OR starts_on <= $3::date) AND (ends_on IS NULL OR ends_on >= $3::date)))
			ORDER BY COALESCE(starts_on, created_at::date) DESC, created_at DESC LIMIT 50`,
			companyID, activeOnly, clock.DateIn(clock.Now(), clock.Jakarta()))
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Announcement, error) { return scan(r) })
		return err
	})
	return out, err
}

func normalize(in *Input) {
	in.Title, in.Body = strings.TrimSpace(in.Title), strings.TrimSpace(in.Body)
	in.StartsOn, in.EndsOn = strings.TrimSpace(in.StartsOn), strings.TrimSpace(in.EndsOn)
}

func (s *Service) Create(ctx context.Context, companyID, accountID uuid.UUID, in Input) (Announcement, error) {
	normalize(&in)
	if e := in.validate(); !e.OK() {
		return Announcement{}, &InputError{Fields: e}
	}
	active := in.IsActive == nil || *in.IsActive
	var a Announcement
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var err error
		a, err = scan(tx.QueryRow(ctx, `INSERT INTO announcements (company_id, title, body, starts_on, ends_on, is_active, created_by)
			VALUES ($1,$2,$3,NULLIF($4,'')::date,NULLIF($5,'')::date,$6,$7) RETURNING `+cols,
			companyID, in.Title, in.Body, in.StartsOn, in.EndsOn, active, accountID))
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "announcement.create", "announcement", a.ID.String(), map[string]any{"title": a.Title})
	})
	return a, err
}

func (s *Service) Update(ctx context.Context, companyID, accountID, id uuid.UUID, in Input) (Announcement, error) {
	normalize(&in)
	if e := in.validate(); !e.OK() {
		return Announcement{}, &InputError{Fields: e}
	}
	active := in.IsActive == nil || *in.IsActive
	var a Announcement
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var err error
		a, err = scan(tx.QueryRow(ctx, `UPDATE announcements SET title=$3, body=$4, starts_on=NULLIF($5,'')::date, ends_on=NULLIF($6,'')::date, is_active=$7, updated_at=now()
			WHERE company_id=$1 AND id=$2 RETURNING `+cols, companyID, id, in.Title, in.Body, in.StartsOn, in.EndsOn, active))
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "announcement.update", "announcement", id.String(), map[string]any{"title": a.Title})
	})
	return a, err
}

func (s *Service) Delete(ctx context.Context, companyID, accountID, id uuid.UUID) error {
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM announcements WHERE company_id=$1 AND id=$2`, companyID, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return activity.Log(ctx, tx, companyID, &accountID, "announcement.delete", "announcement", id.String(), nil)
	})
}
