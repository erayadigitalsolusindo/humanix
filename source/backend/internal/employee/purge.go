package employee

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/httpx"
)

var ErrPurgeSelf = errors.New("tidak bisa menghapus data karyawan sendiri")

// InUseError: akun karyawan masih dibutuhkan data orang lain, mis. menjadi penyetuju.
type InUseError struct{ Usage []string }

func (e *InUseError) Error() string { return "masih dipakai: " + strings.Join(e.Usage, ", ") }

// IASPendingError: IAS belum menerima pencabutan akses, jadi penghapusan ditunda (karyawan sudah nonaktif).
type IASPendingError struct{ Reason string }

func (e *IASPendingError) Error() string { return "akses IAS belum tercabut: " + e.Reason }

// PurgeImpact: akibat penghapusan yang perlu diketahui admin sebelum menyetujui.
type PurgeImpact struct {
	FinalPayslips        int   `json:"final_payslips"`
	CashAdvanceRemaining int64 `json:"cash_advance_remaining"`
	Assets               int   `json:"assets"`
	Subordinates         int   `json:"subordinates"`
}

func (s *Service) PurgeImpact(ctx context.Context, companyID, id uuid.UUID) (PurgeImpact, error) {
	var x PurgeImpact
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT
			(SELECT count(*) FROM payroll_items i JOIN payroll_runs r ON r.id=i.run_id WHERE i.company_id=$1 AND i.employee_id=e.id AND r.status='finalized'),
			(SELECT COALESCE(SUM(remaining),0)::bigint FROM cash_advances WHERE company_id=$1 AND employee_id=e.id AND status='active'),
			(SELECT count(*) FROM assets WHERE company_id=$1 AND employee_id=e.id),
			(SELECT count(*) FROM employees WHERE company_id=$1 AND supervisor_id=e.id)
			FROM employees e WHERE e.company_id=$1 AND e.id=$2`, companyID, id).
			Scan(&x.FinalPayslips, &x.CashAdvanceRemaining, &x.Assets, &x.Subordinates)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return x, ErrNotFound
	}
	return x, err
}

// purgeTarget mengunci karyawan dan mencari akunnya (tertaut, atau beremail sama bila belum pernah tertaut),
// lalu menolak bila akun itu tidak boleh dihapus.
func purgeTarget(ctx context.Context, tx pgx.Tx, companyID, actorID, id uuid.UUID, canManageMembers bool) (employeeNo string, account *uuid.UUID, err error) {
	err = tx.QueryRow(ctx, `SELECT e.employee_no, COALESCE(e.account_id, (SELECT a.id FROM accounts a JOIN company_members cm ON cm.account_id=a.id AND cm.company_id=$1 WHERE lower(a.email)=lower(e.email)))
		FROM employees e WHERE e.company_id=$1 AND e.id=$2 FOR UPDATE OF e`, companyID, id).Scan(&employeeNo, &account)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, ErrNotFound
	}
	if err != nil || account == nil {
		return employeeNo, nil, err
	}
	if *account == actorID {
		return "", nil, ErrPurgeSelf
	}
	var role string
	err = tx.QueryRow(ctx, `SELECT r.name FROM company_members cm JOIN roles r ON r.id=cm.role_id WHERE cm.company_id=$1 AND cm.account_id=$2 FOR UPDATE OF cm`,
		companyID, *account).Scan(&role)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", nil, err
	}
	locked := role == "owner" || (role != "" && role != "employee" && !canManageMembers)
	if !locked {
		target, err := auth.CanEditApps(ctx, tx, companyID, *account)
		if err != nil {
			return "", nil, err
		}
		if target {
			actor, err := auth.CanEditApps(ctx, tx, companyID, actorID)
			if err != nil {
				return "", nil, err
			}
			locked = !actor
		}
	}
	if locked {
		return "", nil, ErrLoginLocked
	}
	// Tahap alur ikut terhapus bersama akun (CASCADE) dan pengajuan orang lain kehilangan penyetujunya.
	var flows, waiting int
	if err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM approval_flow_steps WHERE company_id=$1 AND approver_account_id=$2),
		(SELECT count(*) FROM approval_steps WHERE company_id=$1 AND approver_account_id=$2 AND status='pending' AND employee_id<>$3)`,
		companyID, *account, id).Scan(&flows, &waiting); err != nil {
		return "", nil, err
	}
	var used []string
	if flows > 0 {
		used = append(used, fmt.Sprintf("penyetuju di %d tahap alur persetujuan", flows))
	}
	if waiting > 0 {
		used = append(used, fmt.Sprintf("%d pengajuan karyawan lain menunggu persetujuannya", waiting))
	}
	if len(used) > 0 {
		return "", nil, &InUseError{Usage: used}
	}
	return employeeNo, account, nil
}

// Purge menghapus karyawan beserta semua datanya, akun login, dan akses IAS. syncIAS mengirim pencabutan ke IAS dan
// menunggu hasilnya: keanggotaan HR adalah satu-satunya catatan pencabutan, jadi baru dihapus setelah IAS menerimanya.
func (s *Service) Purge(ctx context.Context, companyID, actorID, id uuid.UUID, canManageMembers bool, syncIAS func(ctx context.Context, companyID, accountID uuid.UUID)) error {
	var account *uuid.UUID
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var err error
		if _, account, err = purgeTarget(ctx, tx, companyID, actorID, id, canManageMembers); err != nil {
			return err
		}
		if err := deactivate(ctx, tx, companyID, actorID, id); err != nil || account == nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE auth_sessions SET revoked_at=now() WHERE account_id=$1 AND company_id=$2 AND revoked_at IS NULL`, *account, companyID)
		return err
	})
	if err != nil {
		return err
	}
	if account != nil {
		syncIAS(ctx, companyID, *account)
	}
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		employeeNo, account, err := purgeTarget(ctx, tx, companyID, actorID, id, canManageMembers)
		if err != nil {
			return err
		}
		if account != nil {
			var pending bool
			var reason string
			err := tx.QueryRow(ctx, `SELECT ias_sync_pending OR 'ias' = ANY(apps), COALESCE(ias_sync_error,'IAS tidak bisa dihubungi.') FROM company_members WHERE company_id=$1 AND account_id=$2`,
				companyID, *account).Scan(&pending, &reason)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if pending {
				return &IASPendingError{Reason: reason}
			}
		}
		if err := purgePayroll(ctx, tx, companyID, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM recruitment_applicants WHERE company_id=$1 AND employee_id=$2`, companyID, id); err != nil {
			return err
		}
		// Presensi, cuti, dokumen, kontrak, wajah, lokasi, KPI, kasbon, dst. ikut terhapus lewat ON DELETE CASCADE.
		if _, err := tx.Exec(ctx, `DELETE FROM employees WHERE company_id=$1 AND id=$2`, companyID, id); err != nil {
			return err
		}
		accountDeleted := false
		if account != nil {
			if accountDeleted, err = purgeAccount(ctx, tx, companyID, *account); err != nil {
				return err
			}
		}
		return activity.Log(ctx, tx, companyID, &actorID, "employee.purge", "employee", id.String(), map[string]any{"employee_no": employeeNo, "account_deleted": accountDeleted})
	})
}

// purgePayroll: draft yang memuat karyawan dikosongkan (wajib dihitung ulang); selain draft hanya identitasnya dihapus
// agar total, jurnal IAS, dan jurnal balik tetap benar.
func purgePayroll(ctx context.Context, tx pgx.Tx, companyID, id uuid.UUID) error {
	rows, err := tx.Query(ctx, `SELECT r.id FROM payroll_runs r WHERE r.company_id=$1 AND r.status='draft'
		AND EXISTS (SELECT 1 FROM payroll_items i WHERE i.run_id=r.id AND i.employee_id=$2) ORDER BY r.id FOR UPDATE`, companyID, id)
	if err != nil {
		return err
	}
	drafts, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	if len(drafts) > 0 {
		if _, err := tx.Exec(ctx, `DELETE FROM payroll_items WHERE company_id=$1 AND run_id = ANY($2)`, companyID, drafts); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE payroll_runs SET gross_total=0, deduction_total=0, pph_total=0, net_total=0, calculated_at=NULL, updated_at=now()
			WHERE company_id=$1 AND id = ANY($2)`, companyID, drafts); err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, `UPDATE payroll_items SET employee_name='Karyawan dihapus', position_name='', ptkp_status=NULL,
		breakdown = COALESCE((SELECT jsonb_agg(b - 'note' - 'advance_id' - 'reimb_id' ORDER BY n) FROM jsonb_array_elements(breakdown) WITH ORDINALITY AS t(b, n)), '[]')
		WHERE company_id=$1 AND employee_id=$2`, companyID, id)
	return err
}

// purgeAccount mengeluarkan akun dari perusahaan; akunnya sendiri dihapus bila tidak dipakai perusahaan lain.
func purgeAccount(ctx context.Context, tx pgx.Tx, companyID, account uuid.UUID) (bool, error) {
	if _, err := tx.Exec(ctx, `DELETE FROM member_invitations i USING accounts a WHERE i.company_id=$1 AND a.id=$2 AND lower(i.email)=lower(a.email)`, companyID, account); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM notifications WHERE company_id=$1 AND account_id=$2`, companyID, account); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM approval_delegations WHERE company_id=$1 AND $2 IN (from_account_id, to_account_id)`, companyID, account); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM company_members WHERE company_id=$1 AND account_id=$2`, companyID, account); err != nil {
		return false, err
	}
	tag, err := tx.Exec(ctx, `DELETE FROM accounts a WHERE a.id=$1 AND NOT EXISTS (SELECT 1 FROM company_members WHERE account_id=a.id)
		AND NOT EXISTS (SELECT 1 FROM memberships WHERE account_id=a.id AND role='owner')`, account)
	return tag.RowsAffected() > 0, err
}

func (s *Service) Activate(ctx context.Context, companyID, actorID, id uuid.UUID) error {
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE employees SET status='active', updated_at=now() WHERE company_id=$1 AND id=$2`, companyID, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		if err := setAccess(ctx, tx, companyID, id, true); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &actorID, "employee.activate", "employee", id.String(), map[string]any{})
	})
}

func employeeID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id karyawan tidak valid.", nil)
	}
	return id, err == nil
}

func (h *Handler) activate(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := employeeID(w, r)
	if !ok {
		return
	}
	if err := h.svc.Activate(r.Context(), p.CompanyID, p.AccountID, id); err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) purgeImpact(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := employeeID(w, r)
	if !ok {
		return
	}
	x, err := h.svc.PurgeImpact(r.Context(), p.CompanyID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, x)
}

func (h *Handler) purge(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	id, ok := employeeID(w, r)
	if !ok {
		return
	}
	if err := h.svc.Purge(r.Context(), p.CompanyID, p.AccountID, id, p.Can("members", "edit"), h.auth.SyncIAS); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
