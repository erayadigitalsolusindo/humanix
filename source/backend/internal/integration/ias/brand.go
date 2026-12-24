package ias

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"eraya-hr/backend/internal/brand"
)

// RunBrand mengirim whitelabel yang tertunda ke IAS, ditandatangani secret klien SSO seperti perusahaan. IAS belum
// dihubungkan = tetap tertunda, lalu terkirim setelah dihubungkan.
func (s *Syncer) RunBrand(ctx context.Context) {
	if s.hr == nil {
		return
	}
	err := s.locked(ctx, "ias-brand", func(conn *pgxpool.Conn) error {
		in, at, pending, err := brand.Pending(ctx, conn)
		if err != nil || !pending {
			return err
		}
		body, err := json.Marshal(in)
		if err != nil {
			return err
		}
		sendErr := call(ctx, func(ctx context.Context) error {
			_, err := s.hr.do(ctx, http.MethodPut, "/api/v1/hr/brand", body)
			return err
		})
		reason := ""
		if sendErr != nil {
			reason = brandReason(sendErr)
		}
		saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), callTimeout)
		defer cancel()
		// Perubahan yang masuk selama pengiriman tetap tertunda.
		_, err = conn.Exec(saveCtx, `UPDATE app_brand SET ias_sync_pending = $2, ias_sync_error = NULLIF($3, '') WHERE updated_at = $1`, at, sendErr != nil, reason)
		return errors.Join(sendErr, err)
	})
	if err != nil {
		slog.Warn("ias sync brand", "err", err)
	}
}

// BrandStatus: keadaan pengiriman terakhir, untuk halaman whitelabel.
type BrandStatus struct {
	Available bool    `json:"ias_available"`
	Pending   bool    `json:"ias_sync_pending"`
	Error     *string `json:"ias_sync_error"`
}

func (s *Syncer) BrandStatus(ctx context.Context) (st BrandStatus, err error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	st.Available = s.hr != nil
	err = s.pool.QueryRow(ctx, `SELECT ias_sync_pending, ias_sync_error FROM app_brand`).Scan(&st.Pending, &st.Error)
	return
}

func brandReason(err error) string {
	var ae *APIError
	if errors.As(err, &ae) {
		switch ae.Status {
		case http.StatusNotFound, http.StatusMethodNotAllowed:
			return "IAS belum menerima whitelabel dari HR. Perbarui IAS dan pastikan SSO_PROVIDER=hr serta SSO_CLIENT_SECRET-nya terisi."
		case http.StatusBadRequest:
			return "IAS menolak isian whitelabel ini."
		}
	}
	return Reason(err)
}
