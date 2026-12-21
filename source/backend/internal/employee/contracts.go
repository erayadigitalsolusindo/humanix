package employee

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/clock"
	"eraya-hr/backend/internal/platform/validate"
)

// MaxContractPDF: panjang data URL maks (±2 MB berkas PDF setelah base64).
const MaxContractPDF = 2_800_000

// ContractReminderDays: kontrak yang berakhir dalam rentang ini masuk daftar dasbor & email pengingat.
const ContractReminderDays = 30

func validateContractPDF(e validate.Errors, a string) {
	if a == "" {
		return
	}
	if !strings.HasPrefix(a, "data:application/pdf;base64,") {
		e.Add("attachment", "harus PDF (data:application/pdf;base64,...)")
	} else if len(a) > MaxContractPDF {
		e.Add("attachment", "ukuran PDF terlalu besar (maks 2 MB)")
	}
}

// SetContractAttachment mengganti lampiran PDF kontrak; string kosong menghapus lampiran.
func (s *Service) SetContractAttachment(ctx context.Context, companyID, accountID, employeeID, contractID uuid.UUID, attachment string) error {
	e := validate.Errors{}
	validateContractPDF(e, attachment)
	if !e.OK() {
		return &InputError{Fields: e}
	}
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE employee_contracts SET attachment=NULLIF($4,'') WHERE company_id=$1 AND employee_id=$2 AND id=$3`, companyID, employeeID, contractID, attachment)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return activity.Log(ctx, tx, companyID, &accountID, "employee.contract.attachment", "employee_contract", contractID.String(), map[string]any{"employee_id": employeeID, "removed": attachment == ""})
	})
}

// ContractAttachment mengembalikan data URL PDF kontrak (kosong = tidak ada lampiran).
func (s *Service) ContractAttachment(ctx context.Context, companyID, employeeID, contractID uuid.UUID) (string, error) {
	var a *string
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT attachment FROM employee_contracts WHERE company_id=$1 AND employee_id=$2 AND id=$3`, companyID, employeeID, contractID).Scan(&a)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	})
	if a == nil {
		return "", err
	}
	return *a, err
}

func expiringTx(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, today string, days int, onlyUnreminded bool) ([]ExpiringContract, error) {
	// Hanya kontrak terakhir (tanggal mulai terbaru) per karyawan aktif: kontrak lama yang sudah diperpanjang tidak diingatkan.
	rows, err := tx.Query(ctx, `SELECT c.id, c.employee_id, c.contract_no, c.contract_type, to_char(c.start_date,'YYYY-MM-DD'), to_char(c.end_date,'YYYY-MM-DD'),
			COALESCE(c.notes,''), c.attachment IS NOT NULL, c.created_at, e.name, e.employee_no, (c.end_date - $2::date)
		FROM employee_contracts c JOIN employees e ON e.id=c.employee_id AND e.status='active'
		WHERE c.company_id=$1 AND c.end_date BETWEEN $2::date AND $2::date + $3::int
		  AND NOT EXISTS (SELECT 1 FROM employee_contracts n WHERE n.company_id=c.company_id AND n.employee_id=c.employee_id AND n.start_date > c.start_date)
		  AND (NOT $4 OR c.reminder_sent_at IS NULL)
		ORDER BY c.end_date, e.name`, companyID, today, days, onlyUnreminded)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ExpiringContract{}
	for rows.Next() {
		var x ExpiringContract
		if err := rows.Scan(&x.ID, &x.EmployeeID, &x.ContractNo, &x.ContractType, &x.StartDate, &x.EndDate, &x.Notes, &x.HasAttachment, &x.CreatedAt, &x.EmployeeName, &x.EmployeeNo, &x.DaysLeft); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func todayWIB() string { return clock.Now().In(clock.Jakarta()).Format("2006-01-02") }

// ExpiringContracts: kontrak yang berakhir dalam `days` hari ke depan (termasuk hari ini).
func (s *Service) ExpiringContracts(ctx context.Context, companyID uuid.UUID, days int) ([]ExpiringContract, error) {
	if days <= 0 || days > 365 {
		days = ContractReminderDays
	}
	var out []ExpiringContract
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var err error
		out, err = expiringTx(ctx, tx, companyID, todayWIB(), days, false)
		return err
	})
	return out, err
}

// SendFunc mengirim satu email (biasanya notify.Mailer.Send).
type SendFunc func(ctx context.Context, to, subject, body string) error

// SendContractReminders (worker, harian) mengirim satu email ringkasan ke pemilik & admin HR berisi kontrak
// yang berakhir ≤ 30 hari dan belum diingatkan, lalu menandainya. Gagal kirim = tidak ditandai, dicoba lagi besok.
func (s *Service) SendContractReminders(ctx context.Context, companyID uuid.UUID, now time.Time, send SendFunc) (int, error) {
	today := now.In(clock.Jakarta()).Format("2006-01-02")
	sent := 0
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		list, err := expiringTx(ctx, tx, companyID, today, ContractReminderDays, true)
		if err != nil || len(list) == 0 {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT a.email FROM company_members m JOIN roles r ON r.id=m.role_id JOIN accounts a ON a.id=m.account_id
			WHERE m.company_id=$1 AND r.name IN ('owner','admin_hr') AND a.email <> '' ORDER BY a.email`, companyID)
		if err != nil {
			return err
		}
		var to []string
		for rows.Next() {
			var em string
			if err := rows.Scan(&em); err != nil {
				rows.Close()
				return err
			}
			to = append(to, em)
		}
		rows.Close()
		if err := rows.Err(); err != nil || len(to) == 0 {
			return err
		}
		var b strings.Builder
		b.WriteString("Kontrak karyawan berikut akan berakhir dalam 30 hari:\n\n")
		ids := make([]uuid.UUID, 0, len(list))
		for _, c := range list {
			fmt.Fprintf(&b, "- %s (%s), kontrak %s berakhir %s (%d hari lagi)\n", c.EmployeeName, c.EmployeeNo, c.ContractNo, *c.EndDate, c.DaysLeft)
			ids = append(ids, c.ID)
		}
		b.WriteString("\nPerpanjang atau akhiri kontrak di menu Karyawan.\n\n— Eraya HR")
		for _, addr := range to {
			if err := send(ctx, addr, fmt.Sprintf("Pengingat: %d kontrak karyawan segera berakhir", len(list)), b.String()); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE employee_contracts SET reminder_sent_at=now() WHERE company_id=$1 AND id = ANY($2)`, companyID, ids); err != nil {
			return err
		}
		sent = len(list)
		return activity.Log(ctx, tx, companyID, nil, "employee.contract.reminder", "employee_contract", "", map[string]any{"contracts": len(list), "recipients": len(to)})
	})
	return sent, err
}
