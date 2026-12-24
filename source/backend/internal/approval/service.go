package approval

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/notification"
	"eraya-hr/backend/internal/platform/clock"
	"eraya-hr/backend/internal/platform/validate"
)

var (
	typeLabels = map[string]string{
		TypeLeave: "Cuti & izin", TypeCorrection: "Koreksi presensi", TypeOvertime: "Lembur",
		TypeReimbursement: "Reimbursement", TypeCashAdvance: "Kasbon", TypeRemoteWork: "WFH / WFA",
	}
	typeLinks = map[string]string{
		TypeLeave: "/leave", TypeCorrection: "/attendance", TypeOvertime: "/payroll",
		TypeReimbursement: "/payroll", TypeCashAdvance: "/payroll", TypeRemoteWork: "/attendance",
	}
)

func typeLabel(t string) string {
	if v, ok := typeLabels[t]; ok {
		return v
	}
	return t
}

// stepRecipients: akun yang boleh memutus tahap aktif (tanpa akun pengaju sendiri).
func stepRecipients(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, reqType, kind, role string, approver, empAccount *uuid.UUID) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	query := func(sql string, args ...any) error {
		rows, err := tx.Query(ctx, sql, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id uuid.UUID
			if err := rows.Scan(&id); err != nil {
				return err
			}
			ids = append(ids, id)
		}
		return rows.Err()
	}
	var err error
	switch kind {
	case "account", "supervisor":
		if approver != nil {
			ids = append(ids, *approver)
			// Penerima delegasi yang berlaku hari ini ikut diberi tahu.
			err = query(`SELECT to_account_id FROM approval_delegations
				WHERE company_id=$1 AND from_account_id=$2 AND $3::date BETWEEN start_date AND end_date`, companyID, *approver, today())
		}
	case "role":
		err = query(`SELECT cm.account_id FROM company_members cm JOIN roles r ON r.id=cm.role_id
			WHERE cm.company_id=$1 AND lower(r.name)=lower($2)`, companyID, role)
	case "permission":
		err = query(`SELECT DISTINCT cm.account_id FROM company_members cm
			JOIN role_permissions rp ON rp.role_id=cm.role_id AND rp.company_id=cm.company_id
			WHERE cm.company_id=$1 AND rp.module=$2 AND rp.action='approve'`, companyID, Modules[reqType])
	}
	if err != nil {
		return nil, err
	}
	out := ids[:0]
	for _, id := range ids {
		if (empAccount == nil || id != *empAccount) && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out, nil
}

// notifyActiveStep mengirim notifikasi ke penyetuju tahap aktif (step_no terkecil yang pending).
func notifyActiveStep(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, reqType string, requestID uuid.UUID) error {
	var kind, role, summary string
	var approver, empAccount *uuid.UUID
	err := tx.QueryRow(ctx, `SELECT s.approver_kind, COALESCE(s.approver_role,''), s.approver_account_id, e.account_id, s.summary
		FROM approval_steps s JOIN employees e ON e.id=s.employee_id
		WHERE s.company_id=$1 AND s.request_type=$2 AND s.request_id=$3 AND s.status='pending'
		ORDER BY s.step_no LIMIT 1`, companyID, reqType, requestID).Scan(&kind, &role, &approver, &empAccount, &summary)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	ids, err := stepRecipients(ctx, tx, companyID, reqType, kind, role, approver, empAccount)
	if err != nil {
		return err
	}
	return notification.Create(ctx, tx, companyID, ids, "approval.pending", "Persetujuan menunggu: "+typeLabel(reqType), summary, "/approvals")
}

type Service struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

func today() string { return clock.DateIn(clock.Now(), clock.Jakarta()) }

// Start membentuk tahap approval untuk pengajuan baru, di transaksi yang sama dengan pembuatannya.
// Alur departemen karyawan menang atas alur umum. Tahap supervisor dilewati bila atasan tidak punya akun;
// tahap yang menunjuk akun karyawan itu sendiri juga dilewati. Tanpa tahap = satu tahap 'permission'
// (pemegang izin modul:approve), agar tetap muncul di kotak persetujuan.
func Start(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, reqType string, requestID, employeeID uuid.UUID, summary string) error {
	var deptID, ownAccount, supAccount *uuid.UUID
	err := tx.QueryRow(ctx, `SELECT e.department_id, e.account_id, s.account_id FROM employees e
		LEFT JOIN employees s ON s.id=e.supervisor_id AND s.status='active'
		WHERE e.company_id=$1 AND e.id=$2`, companyID, employeeID).Scan(&deptID, &ownAccount, &supAccount)
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `INSERT INTO approval_steps (company_id, request_type, request_id, employee_id, summary, step_no, approver_kind, approver_role, approver_account_id)
		SELECT $1, $2, $3, $4, $5, f.step_no, f.approver_kind, f.approver_role, x.acc
		FROM approval_flow_steps f
		CROSS JOIN LATERAL (SELECT CASE f.approver_kind WHEN 'supervisor' THEN $7::uuid ELSE f.approver_account_id END AS acc) x
		WHERE f.company_id=$1 AND f.request_type=$2
		  AND f.department_id IS NOT DISTINCT FROM (
		    CASE WHEN EXISTS (SELECT 1 FROM approval_flow_steps d WHERE d.company_id=$1 AND d.request_type=$2 AND d.department_id=$6::uuid)
		    THEN $6::uuid END)
		  AND (f.approver_kind='role' OR (x.acc IS NOT NULL AND x.acc IS DISTINCT FROM $8::uuid))`,
		companyID, reqType, requestID, employeeID, summary, deptID, supAccount, ownAccount)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		if _, err = tx.Exec(ctx, `INSERT INTO approval_steps (company_id, request_type, request_id, employee_id, summary, step_no, approver_kind)
			VALUES ($1,$2,$3,$4,$5,1,'permission')`, companyID, reqType, requestID, employeeID, summary); err != nil {
			return err
		}
	}
	return notifyActiveStep(ctx, tx, companyID, reqType, requestID)
}

type pendingStep struct {
	id         uuid.UUID
	stepNo     int
	kind, role string
	approver   *uuid.UUID
	empAccount *uuid.UUID
	summary    string
}

// Decide memutus tahap aktif pengajuan. done=true bila pengajuan sudah final: ditolak, disetujui di tahap
// terakhir, atau tanpa alur (lalu butuh Actor.CanApprove). done=false = masih menunggu tahap berikutnya.
func Decide(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, a Actor, reqType string, requestID uuid.UUID, approve bool, note string) (bool, error) {
	rows, err := tx.Query(ctx, `SELECT s.id, s.step_no, s.approver_kind, COALESCE(s.approver_role,''), s.approver_account_id, e.account_id, s.summary
		FROM approval_steps s JOIN employees e ON e.id=s.employee_id
		WHERE s.company_id=$1 AND s.request_type=$2 AND s.request_id=$3 AND s.status='pending'
		ORDER BY s.step_no FOR UPDATE OF s`, companyID, reqType, requestID)
	if err != nil {
		return false, err
	}
	pending, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (pendingStep, error) {
		var p pendingStep
		return p, r.Scan(&p.id, &p.stepNo, &p.kind, &p.role, &p.approver, &p.empAccount, &p.summary)
	})
	if err != nil {
		return false, err
	}
	if len(pending) == 0 {
		var any bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM approval_steps WHERE company_id=$1 AND request_type=$2 AND request_id=$3)`, companyID, reqType, requestID).Scan(&any); err != nil {
			return false, err
		}
		if !any && !a.CanApprove {
			return false, ErrForbidden
		}
		return true, nil
	}
	cur := pending[0]
	if a.Role != "owner" && cur.empAccount != nil && *cur.empAccount == a.AccountID {
		return false, ErrSelfApproval
	}
	delegated := false
	if cur.approver != nil && *cur.approver != a.AccountID {
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM approval_delegations WHERE company_id=$1 AND from_account_id=$2 AND to_account_id=$3 AND $4::date BETWEEN start_date AND end_date)`,
			companyID, *cur.approver, a.AccountID, today()).Scan(&delegated); err != nil {
			return false, err
		}
	}
	if !allowed(a, cur.kind, cur.role, cur.approver, delegated) {
		return false, ErrForbidden
	}
	status := "rejected"
	if approve {
		status = "approved"
	}
	if _, err := tx.Exec(ctx, `UPDATE approval_steps SET status=$1, decided_by=$2, decided_at=now(), note=NULLIF($3,'') WHERE id=$4`,
		status, a.AccountID, strings.TrimSpace(note), cur.id); err != nil {
		return false, err
	}
	if !approve {
		if _, err := tx.Exec(ctx, `UPDATE approval_steps SET status='cancelled' WHERE company_id=$1 AND request_type=$2 AND request_id=$3 AND status='pending'`, companyID, reqType, requestID); err != nil {
			return false, err
		}
	}
	if err := activity.Log(ctx, tx, companyID, &a.AccountID, "approval.step."+status, reqType, requestID.String(),
		map[string]any{"step_no": cur.stepNo, "delegated": delegated}); err != nil {
		return false, err
	}
	done := !approve || len(pending) == 1
	if done {
		if cur.empAccount != nil {
			kind := "approval.approved"
			title := typeLabel(reqType) + " disetujui"
			if !approve {
				kind, title = "approval.rejected", typeLabel(reqType)+" ditolak"
			}
			if err := notification.Create(ctx, tx, companyID, []uuid.UUID{*cur.empAccount}, kind, title, cur.summary, typeLinks[reqType]); err != nil {
				return false, err
			}
		}
	} else if err := notifyActiveStep(ctx, tx, companyID, reqType, requestID); err != nil {
		return false, err
	}
	return done, nil
}

// Cancel menandai semua tahap pending pengajuan sebagai cancelled (pengaju membatalkan sendiri).
func Cancel(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, reqType string, requestID uuid.UUID) error {
	_, err := tx.Exec(ctx, `UPDATE approval_steps SET status='cancelled' WHERE company_id=$1 AND request_type=$2 AND request_id=$3 AND status='pending'`, companyID, reqType, requestID)
	return err
}

// CanView benar bila akun ini penyetuju (atau pernah memutus) salah satu tahap pengajuan,
// dipakai modul lain untuk membuka lampiran pengajuan ke penyetuju.
func CanView(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, a Actor, reqType string, requestID uuid.UUID) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM approval_steps s WHERE s.company_id=$1 AND s.request_type=$2 AND s.request_id=$3
		AND (s.decided_by=$4 OR s.approver_account_id=$4 OR (s.approver_kind='role' AND s.approver_role=$5)
		     OR (s.approver_kind='permission' AND $6)
		     OR EXISTS (SELECT 1 FROM approval_delegations d WHERE d.company_id=s.company_id AND d.from_account_id=s.approver_account_id AND d.to_account_id=$4 AND $7::date BETWEEN d.start_date AND d.end_date)))`,
		companyID, reqType, requestID, a.AccountID, a.Role, a.CanApprove, today()).Scan(&ok)
	return ok, err
}

// Inbox: tahap aktif yang boleh diputus akun ini (termasuk lewat delegasi yang berlaku hari ini).
func (s *Service) Inbox(ctx context.Context, companyID uuid.UUID, a Actor) ([]InboxItem, error) {
	out := []InboxItem{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT s.request_type, s.request_id, s.employee_id, e.name, s.summary, s.step_no,
			(SELECT max(t.step_no) FROM approval_steps t WHERE t.company_id=s.company_id AND t.request_type=s.request_type AND t.request_id=s.request_id),
			s.created_at
			FROM approval_steps s JOIN employees e ON e.id=s.employee_id
			WHERE s.company_id=$1 AND s.status='pending'
			  AND NOT EXISTS (SELECT 1 FROM approval_steps p WHERE p.company_id=s.company_id AND p.request_type=s.request_type AND p.request_id=s.request_id AND p.status='pending' AND p.step_no<s.step_no)
			  AND ($3='owner' OR e.account_id IS DISTINCT FROM $2)
			  AND ($3='owner' OR (s.approver_kind='role' AND s.approver_role=$3) OR s.approver_account_id=$2
			       OR (s.approver_kind='permission' AND s.request_type = ANY($5))
			       OR EXISTS (SELECT 1 FROM approval_delegations d WHERE d.company_id=s.company_id AND d.from_account_id=s.approver_account_id AND d.to_account_id=$2 AND $4::date BETWEEN d.start_date AND d.end_date))
			ORDER BY s.created_at LIMIT 200`, companyID, a.AccountID, a.Role, today(), a.Approvable)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (InboxItem, error) {
			var i InboxItem
			return i, r.Scan(&i.RequestType, &i.RequestID, &i.EmployeeID, &i.EmployeeName, &i.Summary, &i.StepNo, &i.TotalSteps, &i.CreatedAt)
		})
		return err
	})
	return out, err
}

// Steps: riwayat tahap satu pengajuan (kosong bila pengajuan tanpa alur).
func (s *Service) Steps(ctx context.Context, companyID uuid.UUID, reqType string, requestID uuid.UUID) ([]Step, error) {
	out := []Step{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT s.step_no, s.approver_kind, COALESCE(s.approver_role,''), s.approver_account_id,
			COALESCE(ap.name, (SELECT COALESCE(r.label, r.name) FROM roles r WHERE r.company_id=s.company_id AND lower(r.name)=lower(s.approver_role)), ''),
			s.status, COALESCE(d.name,''), s.decided_at, COALESCE(s.note,'')
			FROM approval_steps s LEFT JOIN accounts ap ON ap.id=s.approver_account_id LEFT JOIN accounts d ON d.id=s.decided_by
			WHERE s.company_id=$1 AND s.request_type=$2 AND s.request_id=$3 ORDER BY s.step_no`, companyID, reqType, requestID)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Step, error) {
			var st Step
			return st, r.Scan(&st.StepNo, &st.ApproverKind, &st.ApproverRole, &st.ApproverAccountID, &st.ApproverName, &st.Status, &st.DecidedByName, &st.DecidedAt, &st.Note)
		})
		return err
	})
	return out, err
}

func (s *Service) ListFlows(ctx context.Context, companyID uuid.UUID) ([]FlowStep, error) {
	out := []FlowStep{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT f.id, f.request_type, f.department_id, COALESCE(d.name,''), f.step_no, f.approver_kind,
			COALESCE(f.approver_role,''), f.approver_account_id, COALESCE(a.name,'')
			FROM approval_flow_steps f LEFT JOIN departments d ON d.id=f.department_id LEFT JOIN accounts a ON a.id=f.approver_account_id
			WHERE f.company_id=$1 ORDER BY f.request_type, d.name NULLS FIRST, f.step_no`, companyID)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (FlowStep, error) {
			var f FlowStep
			return f, r.Scan(&f.ID, &f.RequestType, &f.DepartmentID, &f.DepartmentName, &f.StepNo, &f.ApproverKind, &f.ApproverRole, &f.ApproverAccountID, &f.ApproverName)
		})
		return err
	})
	return out, err
}

// SetFlow mengganti seluruh tahap alur (jenis + departemen). Pengajuan yang sudah berjalan tidak berubah.
func (s *Service) SetFlow(ctx context.Context, companyID, accountID uuid.UUID, in FlowInput) ([]FlowStep, error) {
	e := validate.Errors{}
	if !validType(in.RequestType) {
		e.Add("request_type", "jenis pengajuan tidak dikenal")
	}
	if len(in.Steps) > 10 {
		e.Add("steps", "maksimal 10 tahap")
	}
	for _, st := range in.Steps {
		if !slices.Contains(Kinds, st.ApproverKind) {
			e.Add("steps", "jenis penyetuju tahap tidak dikenal")
		}
		if st.ApproverKind == "role" && strings.TrimSpace(st.ApproverRole) == "" {
			e.Add("steps", "tahap peran wajib memilih peran")
		}
		if st.ApproverKind == "account" && (st.ApproverAccountID == nil || *st.ApproverAccountID == uuid.Nil) {
			e.Add("steps", "tahap akun wajib memilih akun")
		}
	}
	if !e.OK() {
		return nil, &InputError{Fields: e}
	}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if in.DepartmentID != nil {
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM departments WHERE company_id=$1 AND id=$2)`, companyID, *in.DepartmentID).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return &InputError{Fields: map[string]string{"department_id": "departemen tidak ditemukan"}}
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM approval_flow_steps WHERE company_id=$1 AND request_type=$2 AND department_id IS NOT DISTINCT FROM $3`,
			companyID, in.RequestType, in.DepartmentID); err != nil {
			return err
		}
		for i, st := range in.Steps {
			var role *string
			var acc *uuid.UUID
			switch st.ApproverKind {
			case "role":
				var name string
				err := tx.QueryRow(ctx, `SELECT name FROM roles WHERE company_id=$1 AND lower(name)=lower($2)`, companyID, strings.TrimSpace(st.ApproverRole)).Scan(&name)
				if errors.Is(err, pgx.ErrNoRows) {
					return &InputError{Fields: map[string]string{"steps": "peran tidak ditemukan: " + st.ApproverRole}}
				}
				if err != nil {
					return err
				}
				role = &name
			case "account":
				var ok bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM company_members WHERE company_id=$1 AND account_id=$2)`, companyID, *st.ApproverAccountID).Scan(&ok); err != nil {
					return err
				}
				if !ok {
					return &InputError{Fields: map[string]string{"steps": "akun penyetuju bukan anggota perusahaan"}}
				}
				acc = st.ApproverAccountID
			}
			if _, err := tx.Exec(ctx, `INSERT INTO approval_flow_steps (company_id, request_type, department_id, step_no, approver_kind, approver_role, approver_account_id)
				VALUES ($1,$2,$3,$4,$5,$6,$7)`, companyID, in.RequestType, in.DepartmentID, i+1, st.ApproverKind, role, acc); err != nil {
				return err
			}
		}
		return activity.Log(ctx, tx, companyID, &accountID, "approval.flow.set", "approval_flow", in.RequestType,
			map[string]any{"department_id": in.DepartmentID, "steps": len(in.Steps)})
	})
	if err != nil {
		return nil, err
	}
	return s.ListFlows(ctx, companyID)
}

// Accounts: anggota perusahaan aktif (id & nama) agar akun tanpa izin members:view bisa memilih penerima delegasi.
func (s *Service) Accounts(ctx context.Context, companyID uuid.UUID) ([]Account, error) {
	rows, err := s.pool.Query(ctx, `SELECT a.id, a.name FROM company_members m JOIN accounts a ON a.id=m.account_id
		WHERE m.company_id=$1 AND a.status='active' ORDER BY a.name`, companyID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Account, error) {
		var a Account
		return a, r.Scan(&a.ID, &a.Name)
	})
}

// ListDelegations: semua delegasi bila all, selain itu hanya yang melibatkan akun ini.
func (s *Service) ListDelegations(ctx context.Context, companyID, accountID uuid.UUID, all bool) ([]Delegation, error) {
	out := []Delegation{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT d.id, d.from_account_id, f.name, d.to_account_id, t.name, to_char(d.start_date,'YYYY-MM-DD'), to_char(d.end_date,'YYYY-MM-DD'), COALESCE(d.reason,''), d.created_at
			FROM approval_delegations d JOIN accounts f ON f.id=d.from_account_id JOIN accounts t ON t.id=d.to_account_id
			WHERE d.company_id=$1 AND ($3 OR d.from_account_id=$2 OR d.to_account_id=$2)
			ORDER BY d.end_date DESC, d.created_at DESC LIMIT 200`, companyID, accountID, all)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Delegation, error) {
			var d Delegation
			return d, r.Scan(&d.ID, &d.FromAccountID, &d.FromAccountName, &d.ToAccountID, &d.ToAccountName, &d.StartDate, &d.EndDate, &d.Reason, &d.CreatedAt)
		})
		return err
	})
	return out, err
}

// CreateDelegation: akun mendelegasikan approval miliknya; mendelegasikan akun lain butuh canManage.
func (s *Service) CreateDelegation(ctx context.Context, companyID, accountID uuid.UUID, canManage bool, in DelegationInput) (Delegation, error) {
	from := accountID
	if in.FromAccountID != nil && *in.FromAccountID != uuid.Nil {
		from = *in.FromAccountID
	}
	if from != accountID && !canManage {
		return Delegation{}, ErrForbidden
	}
	e := validate.Errors{}
	sd, err1 := time.Parse("2006-01-02", strings.TrimSpace(in.StartDate))
	ed, err2 := time.Parse("2006-01-02", strings.TrimSpace(in.EndDate))
	if err1 != nil {
		e.Add("start_date", "format YYYY-MM-DD")
	}
	if err2 != nil {
		e.Add("end_date", "format YYYY-MM-DD")
	}
	if err1 == nil && err2 == nil && ed.Before(sd) {
		e.Add("end_date", "tidak boleh sebelum tanggal mulai")
	}
	if in.ToAccountID == uuid.Nil {
		e.Add("to_account_id", "wajib diisi")
	} else if in.ToAccountID == from {
		e.Add("to_account_id", "tidak boleh sama dengan pemberi delegasi")
	}
	reason := strings.TrimSpace(in.Reason)
	validate.MaxLen(e, "reason", reason, 300)
	if !e.OK() {
		return Delegation{}, &InputError{Fields: e}
	}
	var id uuid.UUID
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM company_members WHERE company_id=$1 AND account_id IN ($2,$3)`, companyID, from, in.ToAccountID).Scan(&n); err != nil {
			return err
		}
		if n != 2 {
			return &InputError{Fields: map[string]string{"to_account_id": "akun bukan anggota perusahaan"}}
		}
		if err := tx.QueryRow(ctx, `INSERT INTO approval_delegations (company_id, from_account_id, to_account_id, start_date, end_date, reason, created_by)
			VALUES ($1,$2,$3,$4::date,$5::date,NULLIF($6,''),$7) RETURNING id`, companyID, from, in.ToAccountID, in.StartDate, in.EndDate, reason, accountID).Scan(&id); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "approval.delegation.create", "approval_delegation", id.String(),
			map[string]any{"from": from, "to": in.ToAccountID, "start": in.StartDate, "end": in.EndDate})
	})
	if err != nil {
		return Delegation{}, err
	}
	items, err := s.ListDelegations(ctx, companyID, accountID, true)
	if err != nil {
		return Delegation{}, err
	}
	for _, d := range items {
		if d.ID == id {
			return d, nil
		}
	}
	return Delegation{}, ErrNotFound
}

func (s *Service) DeleteDelegation(ctx context.Context, companyID, accountID uuid.UUID, canManage bool, id uuid.UUID) error {
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var from uuid.UUID
		var createdBy *uuid.UUID
		err := tx.QueryRow(ctx, `SELECT from_account_id, created_by FROM approval_delegations WHERE company_id=$1 AND id=$2 FOR UPDATE`, companyID, id).Scan(&from, &createdBy)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if !canManage && from != accountID && (createdBy == nil || *createdBy != accountID) {
			return ErrForbidden
		}
		if _, err := tx.Exec(ctx, `DELETE FROM approval_delegations WHERE company_id=$1 AND id=$2`, companyID, id); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "approval.delegation.delete", "approval_delegation", id.String(), map[string]any{})
	})
}
