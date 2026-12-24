package directory

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/integration/ias"
	"eraya-hr/backend/internal/platform/httpx"
	"eraya-hr/backend/internal/platform/validate"
)

// SetIASCompanies: server siap membuat dan menautkan perusahaan di IAS (ias.Syncer.CompaniesEnabled).
func (s *Service) SetIASCompanies(on bool) { s.iasCompanies = on }

var (
	companyCode = regexp.MustCompile(`^[A-Z0-9-]{1,10}$`) // aturan yang sama dengan IAS
	nonDigit    = regexp.MustCompile(`\D`)
)

func (s *Service) checkCompany(in *CompanyInput) error {
	in.Name = strings.TrimSpace(in.Name)
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	in.LegalName = strings.TrimSpace(in.LegalName)
	in.NPWP = strings.TrimSpace(in.NPWP)
	e := validate.Errors{}
	validate.Required(e, "name", in.Name)
	if len(in.Name) > 150 { // batas IAS, dihitung dalam byte
		e.Add("name", "maksimal 150 karakter")
	}
	if in.Code != "" && !companyCode.MatchString(in.Code) {
		e.Add("code", "huruf, angka, atau tanda hubung, maksimal 10")
	}
	validate.MaxLen(e, "legal_name", in.LegalName, 200)
	validate.MaxLen(e, "npwp", in.NPWP, 32)
	if n := len(nonDigit.ReplaceAllString(in.NPWP, "")); in.NPWP != "" && n != 15 && n != 16 {
		e.Add("npwp", "harus 15 atau 16 angka")
	}
	if x := in.IAS; x != nil {
		x.GroupCompanyName = strings.TrimSpace(x.GroupCompanyName)
		if x.IsPKP && in.NPWP == "" {
			e.Add("npwp", "wajib diisi untuk PKP")
		}
		if x.FiscalYearStartMonth < 1 || x.FiscalYearStartMonth > 12 {
			e.Add("fiscal_year_start_month", "bulan 1 sampai 12")
		}
		switch {
		case x.CompanyType != "single" && x.CompanyType != "group":
			e.Add("company_type", "single atau group")
		case (x.CompanyType == "group") != (x.GroupCompanyName != ""):
			e.Add("group_company_name", "wajib diisi hanya untuk perusahaan grup")
		case len(x.GroupCompanyName) > 150:
			e.Add("group_company_name", "maksimal 150 karakter")
		}
	}
	if !e.OK() {
		return &InputError{Fields: e}
	}
	if in.IAS != nil && !s.iasCompanies {
		return ErrIASOff
	}
	return nil
}

// requestIAS mencatat permintaan membuat/menautkan perusahaan di IAS; dikirim setelah commit. Akun ini menjadi pemiliknya di sana.
func requestIAS(ctx context.Context, tx pgx.Tx, companyID, accountID uuid.UUID, in ias.CompanySetup) error {
	in.OwnerID = accountID
	raw, err := json.Marshal(in)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE companies SET ias_setup = $2, ias_sync_pending = true, ias_sync_error = NULL WHERE id = $1`, companyID, raw)
	return err
}

// UpdateCompany mengubah data perusahaan (pemilik organisasi). in.IAS terisi = aktifkan IAS, hanya bila belum tertaut.
// Perusahaan yang tertaut dikirim ulang agar nama, kode, dan NPWP di IAS ikut berubah.
func (s *Service) UpdateCompany(ctx context.Context, accountID, id uuid.UUID, in CompanyInput) error {
	if err := s.checkCompany(&in); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.company_id', $1, true)`, id.String()); err != nil {
			return err
		}
		var name, code string
		var linked bool
		err := tx.QueryRow(ctx, `SELECT c.name, c.code, c.ias_id IS NOT NULL FROM companies c
			JOIN company_members cm ON cm.company_id = c.id AND cm.account_id = $2
			JOIN memberships m ON m.organization_id = c.organization_id AND m.account_id = $2 AND m.role = 'owner'
			WHERE c.id = $1 FOR UPDATE OF c`, id, accountID).Scan(&name, &code, &linked)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotOrgOwner
		}
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE companies SET name = $2, code = $3, legal_name = NULLIF($4, ''), npwp = NULLIF($5, ''),
			ias_sync_pending = ias_sync_pending OR ias_id IS NOT NULL WHERE id = $1`, id, in.Name, in.Code, in.LegalName, in.NPWP); err != nil {
			return err
		}
		if in.IAS != nil && !linked {
			if err = requestIAS(ctx, tx, id, accountID, *in.IAS); err != nil {
				return err
			}
		}
		return activity.Log(ctx, tx, id, &accountID, "company.update", "company", id.String(),
			map[string]any{"from": map[string]any{"name": name, "code": code}, "name": in.Name, "code": in.Code, "npwp": in.NPWP, "ias": in.IAS != nil && !linked})
	})
}

// company mengembalikan satu perusahaan dari daftar milik akun.
func (s *Service) company(ctx context.Context, accountID, id uuid.UUID) (Company, error) {
	list, err := s.ListCompanies(ctx, accountID)
	if err != nil {
		return Company{}, err
	}
	for _, c := range list {
		if c.ID == id {
			return c, nil
		}
	}
	return Company{}, ErrNotOrgOwner
}

func (h *Handler) listCompanies(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	companies, err := h.svc.ListCompanies(r.Context(), p.AccountID)
	if err != nil {
		writeErr(w, err)
		return
	}
	var canCreate bool
	if err := h.svc.pool.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM memberships WHERE account_id = $1 AND role = 'owner')`, p.AccountID).Scan(&canCreate); err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": companies, "can_create": canCreate, "ias_available": h.svc.iasCompanies})
}

func (h *Handler) createCompany(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var in CompanyInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	co, err := h.svc.CreateCompany(r.Context(), p.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	h.sendCompany(w, r, http.StatusCreated, p.AccountID, co.ID)
}

func (h *Handler) updateCompany(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id tidak valid.", nil)
		return
	}
	var in CompanyInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	if err := h.svc.UpdateCompany(r.Context(), p.AccountID, id, in); err != nil {
		writeErr(w, err)
		return
	}
	h.sendCompany(w, r, http.StatusOK, p.AccountID, id)
}

// sendCompany: tersimpan dulu, lalu dikirim ke IAS; respons memuat hasilnya (ias_linked, ias_sync_pending, ias_sync_error).
func (h *Handler) sendCompany(w http.ResponseWriter, r *http.Request, status int, accountID, id uuid.UUID) {
	h.auth.SyncIAS(r.Context(), id, uuid.Nil)
	co, err := h.svc.company(r.Context(), accountID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, status, co)
}
