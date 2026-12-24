package directory

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/brand"
	"eraya-hr/backend/internal/integration/ias"
	"eraya-hr/backend/internal/platform/httpx"
)

// IASBrand mengirim whitelabel ke IAS (ias.Syncer).
type IASBrand interface {
	RunBrand(ctx context.Context)
	BrandStatus(ctx context.Context) (ias.BrandStatus, error)
}

func (h *Handler) SetIASBrand(b IASBrand) { h.iasBrand = b }

// Merek berlaku untuk seluruh instalasi, jadi hanya pemilik organisasi pertama (hasil bootstrap) yang boleh mengubahnya.
func (s *Service) canBrand(ctx context.Context, q brand.DB, accountID uuid.UUID) error {
	var ok bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM memberships WHERE account_id = $1 AND role = 'owner'
		AND organization_id = (SELECT id FROM organizations ORDER BY created_at, id LIMIT 1))`, accountID).Scan(&ok)
	if err == nil && !ok {
		err = ErrBrandOwner
	}
	return err
}

func (s *Service) SaveBrand(ctx context.Context, p auth.Principal, in brand.Input) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := s.canBrand(ctx, tx, p.AccountID); err != nil {
			return err
		}
		if e := in.Normalize(); !e.OK() {
			return &InputError{Fields: e}
		}
		if err := brand.Save(ctx, tx, in); err != nil {
			return err
		}
		if p.CompanyID == uuid.Nil {
			return nil // activity_log milik perusahaan; akun ini belum punya
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('app.company_id', $1, true)`, p.CompanyID.String()); err != nil {
			return err
		}
		return activity.Log(ctx, tx, p.CompanyID, &p.AccountID, "brand.update", "brand", "", map[string]any{
			"text": in.Text, "logo_changed": in.Logo != nil, "favicon_changed": in.Favicon != nil, "login_bg_changed": in.LoginBG != nil})
	})
}

// getBrand publik: halaman login membutuhkannya sebelum ada yang masuk.
func (h *Handler) getBrand(w http.ResponseWriter, r *http.Request) {
	b, err := brand.Get(r.Context(), h.svc.pool)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, b)
}

func (h *Handler) brandImage(w http.ResponseWriter, r *http.Request) {
	img, err := brand.Image(r.Context(), h.svc.pool, chi.URLParam(r, "image"))
	if err != nil {
		writeErr(w, err)
		return
	}
	if img == nil {
		httpx.Error(w, http.StatusNotFound, "HR-DIR-020", "Gambar tidak ditemukan.", nil)
		return
	}
	w.Header().Set("Content-Type", http.DetectContentType(img))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	_, _ = w.Write(img)
}

func (h *Handler) brandStatus(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	if err := h.svc.canBrand(r.Context(), h.svc.pool, p.AccountID); err != nil {
		writeErr(w, err)
		return
	}
	h.writeBrandStatus(w, r)
}

func (h *Handler) saveBrand(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in brand.Input
	if err := httpx.DecodeLarge(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	if err := h.svc.SaveBrand(r.Context(), p, in); err != nil {
		writeErr(w, err)
		return
	}
	// Tersimpan dulu, lalu dikirim ke IAS; gagal = diulang worker.
	if h.iasBrand != nil {
		h.iasBrand.RunBrand(r.Context())
	}
	h.writeBrandStatus(w, r)
}

func (h *Handler) writeBrandStatus(w http.ResponseWriter, r *http.Request) {
	var st ias.BrandStatus
	if h.iasBrand != nil {
		var err error
		if st, err = h.iasBrand.BrandStatus(r.Context()); err != nil {
			writeErr(w, err)
			return
		}
	}
	httpx.JSON(w, http.StatusOK, st)
}
