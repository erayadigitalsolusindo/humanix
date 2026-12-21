package payroll

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/approval"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/money"
	"eraya-hr/backend/internal/platform/validate"
)

var (
	ErrReimbNotFound = errors.New("reimbursement tidak ditemukan")
	ErrReimbNotPend  = errors.New("reimbursement sudah diproses")
)

type Reimbursement struct {
	ID           uuid.UUID  `json:"id"`
	EmployeeID   uuid.UUID  `json:"employee_id"`
	EmployeeName string     `json:"employee_name"`
	Category     string     `json:"category"`
	ExpenseDate  string     `json:"expense_date"`
	Amount       int64      `json:"amount"`
	Note         string     `json:"note,omitempty"`
	ReceiptURL   string     `json:"receipt_url,omitempty"`
	Status       string     `json:"status"`
	ReviewNote   string     `json:"review_note,omitempty"`
	PaidRunID    *uuid.UUID `json:"paid_run_id,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	// Jumlah foto nota; isinya hanya lewat GET /api/v1/reimbursements/{id}/attachments.
	AttachmentCount int `json:"attachment_count"`
}

type ReimbursementInput struct {
	EmployeeID  *uuid.UUID `json:"employee_id"`
	Category    string     `json:"category"`
	ExpenseDate string     `json:"expense_date"`
	Amount      int64      `json:"amount"`
	Note        string     `json:"note"`
	ReceiptURL  string     `json:"receipt_url"`
	Attachments []string   `json:"attachments"` // data URL gambar nota, maks 5
}

const maxReimbAttachments = 5

func (s *Service) ListReimbursements(ctx context.Context, companyID uuid.UUID, status string) ([]Reimbursement, error) {
	out := []Reimbursement{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var st *string
		if v := strings.TrimSpace(status); v != "" {
			st = &v
		}
		rows, err := tx.Query(ctx, `SELECT r.id, r.employee_id, e.name, r.category, to_char(r.expense_date,'YYYY-MM-DD'), r.amount,
			COALESCE(r.note,''), COALESCE(r.receipt_url,''), r.status, COALESCE(r.review_note,''), r.paid_run_id, r.created_at, cardinality(r.attachments)
			FROM reimbursements r JOIN employees e ON e.id=r.employee_id
			WHERE r.company_id=$1 AND ($2::text IS NULL OR r.status=$2)
			ORDER BY CASE r.status WHEN 'pending' THEN 0 ELSE 1 END, r.expense_date DESC, r.created_at DESC LIMIT 200`, companyID, st)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r Reimbursement
			if err := rows.Scan(&r.ID, &r.EmployeeID, &r.EmployeeName, &r.Category, &r.ExpenseDate, &r.Amount, &r.Note, &r.ReceiptURL, &r.Status, &r.ReviewNote, &r.PaidRunID, &r.CreatedAt, &r.AttachmentCount); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

// CreateReimbursement mencatat pengajuan. Tanpa employee_id, karyawan diambil dari akun yang login.
func (s *Service) CreateReimbursement(ctx context.Context, companyID, accountID uuid.UUID, in ReimbursementInput) (Reimbursement, error) {
	e := validate.Errors{}
	cat := strings.TrimSpace(in.Category)
	validate.Required(e, "category", cat)
	validate.MaxLen(e, "category", cat, 80)
	if in.Amount <= 0 {
		e.Add("amount", "harus lebih dari 0")
	}
	if _, err := time.Parse("2006-01-02", strings.TrimSpace(in.ExpenseDate)); err != nil {
		e.Add("expense_date", "format YYYY-MM-DD")
	}
	if r := strings.TrimSpace(in.ReceiptURL); len(r) > 500 {
		e.Add("receipt_url", "maksimal 500 karakter")
	}
	if len(in.Attachments) > maxReimbAttachments {
		e.Add("attachments", fmt.Sprintf("maksimal %d foto nota", maxReimbAttachments))
	}
	for _, a := range in.Attachments {
		if !strings.HasPrefix(a, "data:image/") {
			e.Add("attachments", "lampiran harus berupa data URL gambar")
		} else if len(a) > 700_000 {
			e.Add("attachments", "ukuran tiap foto nota maks 700 KB")
		}
	}
	if in.Attachments == nil {
		in.Attachments = []string{}
	}
	if !e.OK() {
		return Reimbursement{}, inputErr(e)
	}
	employeeID := uuid.Nil
	if in.EmployeeID != nil && *in.EmployeeID != uuid.Nil {
		employeeID = *in.EmployeeID
	} else {
		ref, err := s.emp.ResolveForAccount(ctx, companyID, accountID)
		if err != nil {
			return Reimbursement{}, err
		}
		employeeID = ref.ID
	}
	var id uuid.UUID
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT id FROM employees WHERE company_id=$1 AND id=$2`, companyID, employeeID).Scan(&id); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrReimbNotFound
			}
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO reimbursements (company_id, employee_id, category, expense_date, amount, note, receipt_url, requested_by, attachments)
			VALUES ($1,$2,$3,$4::date,$5,NULLIF($6,''),NULLIF($7,''),$8,$9) RETURNING id`,
			companyID, employeeID, cat, strings.TrimSpace(in.ExpenseDate), in.Amount, strings.TrimSpace(in.Note), strings.TrimSpace(in.ReceiptURL), accountID, in.Attachments).Scan(&id); err != nil {
			return err
		}
		if err := approval.Start(ctx, tx, companyID, approval.TypeReimbursement, id, employeeID,
			fmt.Sprintf("Reimbursement %s %s (%s)", cat, money.Format(in.Amount), strings.TrimSpace(in.ExpenseDate))); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "reimbursement.create", "reimbursement", id.String(), map[string]any{"employee_id": employeeID, "amount": in.Amount})
	})
	if err != nil {
		return Reimbursement{}, err
	}
	return s.GetReimbursement(ctx, companyID, id)
}

func (s *Service) GetReimbursement(ctx context.Context, companyID, id uuid.UUID) (Reimbursement, error) {
	var r Reimbursement
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT r.id, r.employee_id, e.name, r.category, to_char(r.expense_date,'YYYY-MM-DD'), r.amount,
			COALESCE(r.note,''), COALESCE(r.receipt_url,''), r.status, COALESCE(r.review_note,''), r.paid_run_id, r.created_at, cardinality(r.attachments)
			FROM reimbursements r JOIN employees e ON e.id=r.employee_id WHERE r.company_id=$1 AND r.id=$2`, companyID, id).
			Scan(&r.ID, &r.EmployeeID, &r.EmployeeName, &r.Category, &r.ExpenseDate, &r.Amount, &r.Note, &r.ReceiptURL, &r.Status, &r.ReviewNote, &r.PaidRunID, &r.CreatedAt, &r.AttachmentCount)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrReimbNotFound
		}
		return err
	})
	return r, err
}

// ReviewReimbursement menyetujui atau menolak pengajuan; reimbursement approved masuk payroll berikutnya.
func (s *Service) ReviewReimbursement(ctx context.Context, companyID, id uuid.UUID, a approval.Actor, approve bool, note string) (Reimbursement, error) {
	accountID := a.AccountID
	status := "rejected"
	if approve {
		status = "approved"
	}
	var r Reimbursement
	var email string
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var cur string
		var empID uuid.UUID
		err := tx.QueryRow(ctx, `SELECT status, employee_id FROM reimbursements WHERE company_id=$1 AND id=$2 FOR UPDATE`, companyID, id).Scan(&cur, &empID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrReimbNotFound
		}
		if err != nil {
			return err
		}
		if cur != "pending" {
			return ErrReimbNotPend
		}
		done, err := approval.Decide(ctx, tx, companyID, a, approval.TypeReimbursement, id, approve, note)
		if err != nil {
			return err
		}
		if done {
			if _, err := tx.Exec(ctx, `UPDATE reimbursements SET status=$1, reviewed_by=$2, reviewed_at=now(), review_note=NULLIF($3,''), updated_at=now() WHERE company_id=$4 AND id=$5`,
				status, accountID, strings.TrimSpace(note), companyID, id); err != nil {
				return err
			}
			if err := activity.Log(ctx, tx, companyID, &accountID, "reimbursement."+status, "reimbursement", id.String(), map[string]any{"employee_id": empID}); err != nil {
				return err
			}
			_ = tx.QueryRow(ctx, `SELECT COALESCE(email,'') FROM employees WHERE id=$1`, empID).Scan(&email)
		}
		err = tx.QueryRow(ctx, `SELECT r.id, r.employee_id, e.name, r.category, to_char(r.expense_date,'YYYY-MM-DD'), r.amount,
			COALESCE(r.note,''), COALESCE(r.receipt_url,''), r.status, COALESCE(r.review_note,''), r.paid_run_id, r.created_at, cardinality(r.attachments)
			FROM reimbursements r JOIN employees e ON e.id=r.employee_id WHERE r.company_id=$1 AND r.id=$2`, companyID, id).
			Scan(&r.ID, &r.EmployeeID, &r.EmployeeName, &r.Category, &r.ExpenseDate, &r.Amount, &r.Note, &r.ReceiptURL, &r.Status, &r.ReviewNote, &r.PaidRunID, &r.CreatedAt, &r.AttachmentCount)
		return err
	})
	if err != nil {
		return Reimbursement{}, err
	}
	if s.mailer != nil && strings.TrimSpace(email) != "" {
		label := "ditolak"
		if approve {
			label = "disetujui dan akan dibayarkan lewat payroll"
		}
		body := fmt.Sprintf("Halo %s,\n\nPengajuan reimbursement Anda sebesar %s (%s, %s) telah %s.%s\n\n— Eraya HR",
			r.EmployeeName, money.Format(r.Amount), r.Category, r.ExpenseDate, label, noteSuffix(r.ReviewNote))
		s.mailer.SendBestEffort(email, "Status reimbursement: "+status, body)
	}
	return r, nil
}

// ListMyReimbursements mengembalikan pengajuan milik karyawan yang tertaut ke akun.
func (s *Service) ListMyReimbursements(ctx context.Context, companyID, accountID uuid.UUID) ([]Reimbursement, error) {
	ref, err := s.emp.ResolveForAccount(ctx, companyID, accountID)
	if err != nil {
		return nil, err
	}
	out := []Reimbursement{}
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT r.id, r.employee_id, e.name, r.category, to_char(r.expense_date,'YYYY-MM-DD'), r.amount,
			COALESCE(r.note,''), COALESCE(r.receipt_url,''), r.status, COALESCE(r.review_note,''), r.paid_run_id, r.created_at, cardinality(r.attachments)
			FROM reimbursements r JOIN employees e ON e.id=r.employee_id
			WHERE r.company_id=$1 AND r.employee_id=$2 ORDER BY r.created_at DESC LIMIT 100`, companyID, ref.ID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r Reimbursement
			if err := rows.Scan(&r.ID, &r.EmployeeID, &r.EmployeeName, &r.Category, &r.ExpenseDate, &r.Amount, &r.Note, &r.ReceiptURL, &r.Status, &r.ReviewNote, &r.PaidRunID, &r.CreatedAt, &r.AttachmentCount); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

// ReimbursementAttachments mengembalikan foto nota bagi pemegang payroll:view, pengaju sendiri,
// atau penyetuju (tahap mana pun) pengajuan itu.
func (s *Service) ReimbursementAttachments(ctx context.Context, companyID, id uuid.UUID, a approval.Actor, canView bool) ([]string, error) {
	var out []string
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var own bool
		err := tx.QueryRow(ctx, `SELECT r.attachments, e.account_id IS NOT DISTINCT FROM $3 FROM reimbursements r JOIN employees e ON e.id=r.employee_id
			WHERE r.company_id=$1 AND r.id=$2`, companyID, id, a.AccountID).Scan(&out, &own)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrReimbNotFound
		}
		if err != nil || canView || own {
			return err
		}
		ok, err := approval.CanView(ctx, tx, companyID, a, approval.TypeReimbursement, id)
		if err == nil && !ok {
			err = approval.ErrForbidden
		}
		return err
	})
	return out, err
}

func noteSuffix(note string) string {
	if strings.TrimSpace(note) == "" {
		return ""
	}
	return "\nCatatan: " + note
}
