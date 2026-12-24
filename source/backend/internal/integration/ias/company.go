package ias

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/db"
)

// CompanySetup: isian khusus IAS saat perusahaan dibuat di sana (companies.ias_setup).
type CompanySetup struct {
	IsPKP                bool      `json:"is_pkp"`
	FiscalYearStartMonth int       `json:"fiscal_year_start_month"`
	CompanyType          string    `json:"company_type"` // single | group
	GroupCompanyName     string    `json:"group_company_name"`
	OwnerID              uuid.UUID `json:"owner_id"` // diisi server: akun HR yang menjadi pemilik di IAS
}

type companyOwner struct {
	Sub   uuid.UUID `json:"sub"`
	Email string    `json:"email"`
	Name  string    `json:"name"`
}

type companyData struct {
	Name string `json:"name"`
	Code string `json:"code"`
	NPWP string `json:"npwp"`
	CompanySetup
}

type companyInput struct {
	Issuer    string       `json:"issuer"`
	CompanyID string       `json:"company_id,omitempty"` // perusahaan IAS yang sudah ada, dibuktikan dengan kunci API-nya
	Siblings  []uuid.UUID  `json:"siblings"`
	Owner     companyOwner `json:"owner"`
	Company   companyData  `json:"company"`
}

type companyResult struct {
	ID     uuid.UUID `json:"id"`
	Code   string    `json:"code"`
	NPWP   *string   `json:"npwp"`
	KeyID  string    `json:"key_id"`
	Secret string    `json:"secret"`
}

// EnableCompanies mengizinkan perusahaan dibuat dan ditautkan di IAS. Permintaannya ditandatangani dengan secret klien SSO,
// karena kunci API baru ada setelah perusahaannya dibuat.
func (s *Syncer) EnableCompanies(baseURL, clientSecret string) {
	if baseURL != "" && len(clientSecret) >= 32 {
		s.hr = New(Config{BaseURL: baseURL, KeyID: "hr", Secret: clientSecret})
	}
}

func (s *Syncer) CompaniesEnabled() bool { return s.hr != nil }

// runCompanies mengirim perusahaan yang tertunda, sebelum anggotanya.
func (s *Syncer) runCompanies(ctx context.Context, companyID uuid.UUID) {
	if s.hr == nil {
		return
	}
	rows, err := s.pool.Query(ctx, `SELECT id FROM companies WHERE ias_sync_pending AND ($1::uuid = $2::uuid OR id = $1) ORDER BY created_at`, companyID, uuid.Nil)
	if err != nil {
		slog.Error("ias sync company", "err", err)
		return
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		slog.Error("ias sync company", "err", err)
		return
	}
	for _, id := range ids {
		if err := s.pushCompany(ctx, id); err != nil {
			slog.Warn("ias sync company", "company_id", id, "err", err)
		}
	}
}

func (s *Syncer) pushCompany(ctx context.Context, id uuid.UUID) error {
	return s.locked(ctx, "ias-company "+id.String(), func(conn *pgxpool.Conn) error {
		// Dibaca setelah kunci dipegang: pengirim sebelumnya mungkin baru menyimpan kredensialnya.
		var pending bool
		var raw []byte
		in := companyInput{Issuer: s.issuer}
		err := conn.QueryRow(ctx, `SELECT ias_sync_pending, name, code, COALESCE(npwp, ''), COALESCE(ias_setup, '{}'),
				ARRAY(SELECT o.id FROM companies o WHERE o.organization_id = c.organization_id AND o.ias_id IS NOT NULL)
			FROM companies c WHERE id = $1`, id).Scan(&pending, &in.Company.Name, &in.Company.Code, &in.Company.NPWP, &raw, &in.Siblings)
		if errors.Is(err, pgx.ErrNoRows) || err == nil && !pending {
			return nil
		}
		if err != nil {
			return err
		}
		name, code, npwp := in.Company.Name, in.Company.Code, in.Company.NPWP
		if err = json.Unmarshal(raw, &in.Company.CompanySetup); err != nil {
			return err
		}
		sendErr := s.sendCompany(ctx, conn, id, &in, name, code, npwp)
		if sendErr == nil {
			return nil
		}
		saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), callTimeout)
		defer cancel()
		_, err = conn.Exec(saveCtx, `UPDATE companies SET ias_sync_error = $2 WHERE id = $1 AND ias_sync_pending`, id, companyReason(sendErr))
		return errors.Join(sendErr, err)
	})
}

func (s *Syncer) sendCompany(ctx context.Context, conn *pgxpool.Conn, id uuid.UUID, in *companyInput, name, code, npwp string) error {
	c, err := s.store.ClientFor(ctx, id)
	if err != nil {
		return err
	}
	owner := in.Company.OwnerID
	if c.Configured() {
		// Kunci API yang berlaku membuktikan pemilik buku IAS itu mengizinkan HR memakainya.
		var co Company
		if err = call(ctx, func(ctx context.Context) (err error) { co, err = c.GetCompany(ctx); return }); err != nil {
			return err
		}
		in.CompanyID, in.Company.CompanySetup = co.ID, CompanySetup{} // isian itu hanya untuk perusahaan baru
	} else {
		var verified bool
		in.Owner.Sub = owner
		err = conn.QueryRow(ctx, `SELECT email, name, email_verified_at IS NOT NULL OR lower(email) LIKE '%' || $2 FROM accounts WHERE id = $1`,
			owner, auth.PlaceholderDomain).Scan(&in.Owner.Email, &in.Owner.Name, &verified)
		if err == nil && !verified {
			err = errUnverified
		}
		if err != nil {
			return err
		}
	}
	var res companyResult
	if err = call(ctx, func(ctx context.Context) error {
		body, err := json.Marshal(in)
		if err != nil {
			return err
		}
		raw, err := s.hr.do(ctx, http.MethodPut, "/api/v1/hr/companies/"+id.String(), body)
		if err != nil {
			return err
		}
		if err = json.Unmarshal(raw, &res); err != nil || res.ID == uuid.Nil {
			return fmt.Errorf("respons IAS tidak valid: %w", err)
		}
		return nil
	}); err != nil {
		return err
	}
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*callTimeout)
	defer cancel()
	if res.Secret != "" {
		// Pembuat menjadi pemilik di IAS. Ditulis sebelum kredensial: bila terputus di antaranya, pengiriman berikutnya mengulang keduanya.
		if err = db.WithCompany(saveCtx, s.pool, id, func(tx pgx.Tx) error {
			_, err := tx.Exec(saveCtx, `UPDATE company_members SET ias_role = 'owner', ias_sync_pending = false, ias_sync_error = NULL,
				apps = CASE WHEN 'ias' = ANY(apps) THEN apps ELSE apps || '{ias}' END WHERE company_id = $1 AND account_id = $2`, id, owner)
			return err
		}); err != nil {
			return err
		}
		if _, err = s.store.Save(saveCtx, id, owner, CredentialInput{BaseURL: s.hr.cfg.BaseURL, KeyID: res.KeyID, Secret: res.Secret}); err != nil {
			return err
		}
	}
	// Kode dan NPWP yang kosong di HR diisi dari IAS. Perubahan yang masuk selama pengiriman tetap tertunda.
	_, err = conn.Exec(saveCtx, `UPDATE companies SET ias_id = $2, ias_sync_error = NULL,
			code = COALESCE(NULLIF(code, ''), $3), npwp = COALESCE(npwp, $4),
			ias_sync_pending = NOT (name = $5 AND code = $6 AND COALESCE(npwp, '') = $7)
		WHERE id = $1`, id, res.ID, res.Code, res.NPWP, name, code, npwp)
	return err
}

func companyReason(err error) string {
	var ae *APIError
	if errors.As(err, &ae) {
		switch {
		case ae.Status == http.StatusNotFound:
			return "IAS belum menerima perusahaan dari HR. Perbarui IAS dan pastikan SSO_PROVIDER=hr serta SSO_CLIENT_SECRET-nya terisi."
		case strings.Contains(ae.Body, `"invalid_input"`):
			return "IAS menolak data perusahaan. Periksa nama, kode, dan NPWP."
		}
	}
	return Reason(err)
}
