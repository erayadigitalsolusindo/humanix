package payroll

// HR-PR-19: multi NPWP pemotong PPh 21. Pemotong karyawan = pemotong cabangnya, else default, else perusahaan.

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
	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/httpx"
)

type Withholder struct {
	ID         uuid.UUID   `json:"id"`
	Name       string      `json:"name"`
	NPWP       string      `json:"npwp"`
	Address    string      `json:"address"`
	SignerName string      `json:"signer_name"`
	SignerNPWP string      `json:"signer_npwp"`
	IsDefault  bool        `json:"is_default"`
	BranchIDs  []uuid.UUID `json:"branch_ids"`
	UpdatedAt  time.Time   `json:"updated_at"`
}

type WithholderInput struct {
	Name       string      `json:"name"`
	NPWP       string      `json:"npwp"`
	Address    string      `json:"address"`
	SignerName string      `json:"signer_name"`
	SignerNPWP string      `json:"signer_npwp"`
	IsDefault  bool        `json:"is_default"`
	BranchIDs  []uuid.UUID `json:"branch_ids"` // cabang yang memakai pemotong ini (menggantikan daftar sebelumnya)
}

// digits: NPWP 15 digit lama atau 16 digit (NIK/NPWP baru), tanda baca diabaikan.
func digits(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (in *WithholderInput) validate() error {
	in.Name, in.Address, in.SignerName = strings.TrimSpace(in.Name), strings.TrimSpace(in.Address), strings.TrimSpace(in.SignerName)
	in.NPWP, in.SignerNPWP = digits(in.NPWP), digits(in.SignerNPWP)
	f := map[string]string{}
	if in.Name == "" || len(in.Name) > 150 {
		f["name"] = "wajib, maks 150 karakter"
	}
	if n := len(in.NPWP); n != 15 && n != 16 {
		f["npwp"] = "harus 15 atau 16 digit"
	}
	if n := len(in.SignerNPWP); n != 0 && n != 15 && n != 16 {
		f["signer_npwp"] = "harus 15 atau 16 digit"
	}
	if len(f) > 0 {
		return &InputError{Fields: f}
	}
	return nil
}

func (s *Service) ListWithholders(ctx context.Context, companyID uuid.UUID) ([]Withholder, error) {
	out := []Withholder{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT w.id, w.name, w.npwp, w.address, w.signer_name, w.signer_npwp, w.is_default, w.updated_at,
				COALESCE(array_agg(b.id) FILTER (WHERE b.id IS NOT NULL), '{}')
			FROM tax_withholders w LEFT JOIN branches b ON b.withholder_id=w.id AND b.company_id=w.company_id
			WHERE w.company_id=$1 GROUP BY w.id ORDER BY w.is_default DESC, w.name`, companyID)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Withholder, error) {
			var w Withholder
			err := r.Scan(&w.ID, &w.Name, &w.NPWP, &w.Address, &w.SignerName, &w.SignerNPWP, &w.IsDefault, &w.UpdatedAt, &w.BranchIDs)
			return w, err
		})
		return err
	})
	return out, err
}

// SaveWithholder membuat (id nil) atau mengubah pemotong; branch_ids menggantikan penugasan cabang.
func (s *Service) SaveWithholder(ctx context.Context, companyID, accountID uuid.UUID, id *uuid.UUID, in WithholderInput) error {
	if err := in.validate(); err != nil {
		return err
	}
	if in.BranchIDs == nil {
		in.BranchIDs = []uuid.UUID{}
	}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if in.IsDefault {
			if _, err := tx.Exec(ctx, `UPDATE tax_withholders SET is_default=false WHERE company_id=$1 AND is_default`, companyID); err != nil {
				return err
			}
		}
		var wid uuid.UUID
		var err error
		if id == nil {
			err = tx.QueryRow(ctx, `INSERT INTO tax_withholders (company_id, name, npwp, address, signer_name, signer_npwp, is_default)
				VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`, companyID, in.Name, in.NPWP, in.Address, in.SignerName, in.SignerNPWP, in.IsDefault).Scan(&wid)
		} else {
			err = tx.QueryRow(ctx, `UPDATE tax_withholders SET name=$3, npwp=$4, address=$5, signer_name=$6, signer_npwp=$7, is_default=$8, updated_at=now()
				WHERE company_id=$1 AND id=$2 RETURNING id`, companyID, *id, in.Name, in.NPWP, in.Address, in.SignerName, in.SignerNPWP, in.IsDefault).Scan(&wid)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if isUnique(err) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE branches SET withholder_id=NULL WHERE company_id=$1 AND withholder_id=$2 AND NOT (id = ANY($3::uuid[]))`, companyID, wid, in.BranchIDs); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE branches SET withholder_id=$2 WHERE company_id=$1 AND id = ANY($3::uuid[])`, companyID, wid, in.BranchIDs)
		if err != nil {
			return err
		}
		if int(tag.RowsAffected()) != len(in.BranchIDs) {
			return ErrNotFound
		}
		return activity.Log(ctx, tx, companyID, &accountID, "payroll.withholder.save", "tax_withholder", wid.String(),
			map[string]any{"npwp": in.NPWP, "default": in.IsDefault, "branches": len(in.BranchIDs)})
	})
	return err
}

func (s *Service) DeleteWithholder(ctx context.Context, companyID, accountID, id uuid.UUID) error {
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM tax_withholders WHERE company_id=$1 AND id=$2`, companyID, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return activity.Log(ctx, tx, companyID, &accountID, "payroll.withholder.delete", "tax_withholder", id.String(), nil)
	})
}

// attachWithholders mengisi pemotong per bukti potong A1.
func attachWithholders(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, slips []A1Slip) error {
	if len(slips) == 0 {
		return nil
	}
	var coName, coNPWP string
	if err := tx.QueryRow(ctx, `SELECT name, COALESCE(npwp,'') FROM companies WHERE id=$1`, companyID).Scan(&coName, &coNPWP); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `SELECT e.id, COALESCE(wb.name, wd.name, ''), COALESCE(wb.npwp, wd.npwp, '')
		FROM employees e LEFT JOIN branches b ON b.id=e.branch_id
		LEFT JOIN tax_withholders wb ON wb.id=b.withholder_id
		LEFT JOIN tax_withholders wd ON wd.company_id=e.company_id AND wd.is_default
		WHERE e.company_id=$1`, companyID)
	if err != nil {
		return err
	}
	type wh struct{ name, npwp string }
	m := map[uuid.UUID]wh{}
	for rows.Next() {
		var id uuid.UUID
		var w wh
		if err := rows.Scan(&id, &w.name, &w.npwp); err != nil {
			rows.Close()
			return err
		}
		m[id] = w
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range slips {
		w := m[slips[i].EmployeeID]
		if w.npwp == "" {
			w = wh{coName, coNPWP}
		}
		slips[i].WithholderName, slips[i].WithholderNPWP = w.name, w.npwp
	}
	return nil
}

func (h *Handler) listWithholders(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	items, err := h.svc.ListWithholders(r.Context(), p.CompanyID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) saveWithholder(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	var id *uuid.UUID
	if raw := chi.URLParam(r, "id"); raw != "" {
		v, err := uuid.Parse(raw)
		if err != nil {
			httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id pemotong tidak valid.", nil)
			return
		}
		id = &v
	}
	var in WithholderInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	if err := h.svc.SaveWithholder(r.Context(), p.CompanyID, p.AccountID, id, in); err != nil {
		writeErr(w, err)
		return
	}
	h.listWithholders(w, r)
}

func (h *Handler) deleteWithholder(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id pemotong tidak valid.", nil)
		return
	}
	if err := h.svc.DeleteWithholder(r.Context(), p.CompanyID, p.AccountID, id); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
