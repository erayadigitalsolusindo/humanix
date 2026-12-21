package payroll

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/integration/ias"
	"eraya-hr/backend/internal/platform/validate"
)

// Honorarium: pembayaran kepada bukan pegawai beserta PPh 21 yang dipotong (HR-PR-05).
type Honorarium struct {
	ID          uuid.UUID `json:"id"`
	PayeeName   string    `json:"payee_name"`
	PayeeNIK    string    `json:"payee_nik"`
	PayeeNPWP   string    `json:"payee_npwp"`
	PaymentDate string    `json:"payment_date"`
	Description string    `json:"description"`
	Gross       int64     `json:"gross"`
	DPP         int64     `json:"dpp"`
	PPh21       int64     `json:"pph21"`
	Net         int64     `json:"net"`
	BPNo        string    `json:"bp_no"` // nomor bukti potong BP21/<tahun>/<urut>
	IASStatus   string    `json:"ias_status"`
	IASRef      *string   `json:"ias_ref"`
	IASError    *string   `json:"ias_error"`
	CreatedAt   time.Time `json:"created_at"`
}

type HonorariumInput struct {
	PayeeName   string `json:"payee_name"`
	PayeeNIK    string `json:"payee_nik"`
	PayeeNPWP   string `json:"payee_npwp"`
	PaymentDate string `json:"payment_date"`
	Description string `json:"description"`
	Gross       int64  `json:"gross"`
}

var nikRe = regexp.MustCompile(`^[0-9]{16}$`)

// honorariumTax: DPP = 50% bruto; PPh = Pasal 17 atas DPP kumulatif tahun berjalan dikurangi PPh atas DPP sebelumnya,
// sehingga pembayaran berkesinambungan ke penerima yang sama naik ke lapisan tarif berikutnya.
func honorariumTax(gross, priorDPP int64) (dpp, tax int64) {
	dpp = gross / 2
	return dpp, Pasal17Annual(priorDPP+dpp) - Pasal17Annual(priorDPP)
}

func (s *Service) CreateHonorarium(ctx context.Context, companyID, accountID uuid.UUID, in HonorariumInput) (Honorarium, error) {
	in.PayeeName, in.PayeeNIK = strings.TrimSpace(in.PayeeName), strings.TrimSpace(in.PayeeNIK)
	in.PayeeNPWP, in.Description = strings.TrimSpace(in.PayeeNPWP), strings.TrimSpace(in.Description)
	e := validate.Errors{}
	validate.Required(e, "payee_name", in.PayeeName)
	validate.MaxLen(e, "payee_name", in.PayeeName, 200)
	if !nikRe.MatchString(in.PayeeNIK) {
		e.Add("payee_nik", "NIK 16 digit")
	}
	validate.MaxLen(e, "payee_npwp", in.PayeeNPWP, 30)
	validate.Required(e, "description", in.Description)
	validate.MaxLen(e, "description", in.Description, 300)
	pd, err := time.Parse("2006-01-02", in.PaymentDate)
	if err != nil {
		e.Add("payment_date", "format YYYY-MM-DD")
	}
	if in.Gross <= 0 {
		e.Add("gross", "harus lebih dari 0")
	}
	if !e.OK() {
		return Honorarium{}, &InputError{Fields: e}
	}
	var h Honorarium
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		// Kunci per penerima agar dua pembayaran serentak tidak memakai DPP kumulatif yang sama.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1::text || $2, 0))`, companyID, in.PayeeNIK); err != nil {
			return err
		}
		// Pembayaran mundur sebelum pembayaran lain penerima yang sama akan membuat PPh berikutnya salah: tolak.
		var later bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM honorarium_payments WHERE company_id=$1 AND payee_nik=$2
			AND date_trunc('year', payment_date)=date_trunc('year', $3::date) AND payment_date > $3::date)`, companyID, in.PayeeNIK, in.PaymentDate).Scan(&later); err != nil {
			return err
		}
		if later {
			return ErrInvalidState
		}
		var prior int64
		if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(dpp),0) FROM honorarium_payments
			WHERE company_id=$1 AND payee_nik=$2 AND date_trunc('year', payment_date)=date_trunc('year', $3::date) AND payment_date <= $3::date`,
			companyID, in.PayeeNIK, in.PaymentDate).Scan(&prior); err != nil {
			return err
		}
		dpp, tax := honorariumTax(in.Gross, prior)
		// Nomor bukti potong berurutan per perusahaan per tahun; kunci perusahaan+tahun agar tidak bentrok.
		year := in.PaymentDate[:4]
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1::text || 'bp21' || $2, 0))`, companyID, year); err != nil {
			return err
		}
		var seq int
		if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(substring(bp_no from '[0-9]+$')::int),0)+1 FROM honorarium_payments WHERE company_id=$1 AND bp_no LIKE $2`,
			companyID, "BP21/"+year+"/%").Scan(&seq); err != nil {
			return err
		}
		bpNo := fmt.Sprintf("BP21/%s/%04d", year, seq)
		if err := tx.QueryRow(ctx, `INSERT INTO honorarium_payments (company_id, payee_name, payee_nik, payee_npwp, payment_date, description, gross, dpp, pph21, net, bp_no, created_by)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) RETURNING `+honorCols,
			companyID, in.PayeeName, in.PayeeNIK, in.PayeeNPWP, pd, in.Description, in.Gross, dpp, tax, in.Gross-tax, bpNo, accountID).Scan(honorDest(&h)...); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "payroll.honorarium.create", "honorarium_payment", h.ID.String(),
			map[string]any{"payee_name": h.PayeeName, "gross": h.Gross, "pph21": h.PPh21})
	})
	return h, err
}

const honorCols = `id, payee_name, payee_nik, payee_npwp, to_char(payment_date,'YYYY-MM-DD'), description, gross, dpp, pph21, net, bp_no, ias_status, ias_ref, ias_error, created_at`

func honorDest(h *Honorarium) []any {
	return []any{&h.ID, &h.PayeeName, &h.PayeeNIK, &h.PayeeNPWP, &h.PaymentDate, &h.Description, &h.Gross, &h.DPP, &h.PPh21, &h.Net,
		&h.BPNo, &h.IASStatus, &h.IASRef, &h.IASError, &h.CreatedAt}
}

// ListHonorarium: pembayaran honorarium per tahun (urut tanggal).
func (s *Service) ListHonorarium(ctx context.Context, companyID uuid.UUID, year string) ([]Honorarium, error) {
	out := []Honorarium{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+honorCols+` FROM honorarium_payments WHERE company_id=$1 AND to_char(payment_date,'YYYY')=$2
			ORDER BY payment_date DESC, created_at DESC`, companyID, year)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var h Honorarium
			if err := rows.Scan(honorDest(&h)...); err != nil {
				return err
			}
			out = append(out, h)
		}
		return rows.Err()
	})
	return out, err
}

// DeleteHonorarium hanya untuk pembayaran terakhir penerima di tahun itu, agar PPh pembayaran sesudahnya tidak jadi salah.
func (s *Service) DeleteHonorarium(ctx context.Context, companyID, accountID, id uuid.UUID) error {
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var h Honorarium
		err := tx.QueryRow(ctx, `SELECT `+honorCols+` FROM honorarium_payments WHERE company_id=$1 AND id=$2 FOR UPDATE`, companyID, id).Scan(honorDest(&h)...)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		var later bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM honorarium_payments WHERE company_id=$1 AND payee_nik=$2 AND id<>$3
			AND date_trunc('year', payment_date)=date_trunc('year', $4::date) AND (payment_date > $4::date OR (payment_date = $4::date AND created_at > $5)))`,
			companyID, h.PayeeNIK, id, h.PaymentDate, h.CreatedAt).Scan(&later); err != nil {
			return err
		}
		// Jurnal yang sudah ada di IAS harus dibatalkan di IAS dulu; hapus hanya untuk none/failed/reversed.
		if later || h.IASStatus == "draft" || h.IASStatus == "posted" {
			return ErrInvalidState
		}
		if _, err := tx.Exec(ctx, `DELETE FROM honorarium_payments WHERE company_id=$1 AND id=$2`, companyID, id); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "payroll.honorarium.delete", "honorarium_payment", id.String(),
			map[string]any{"payee_name": h.PayeeName, "gross": h.Gross, "pph21": h.PPh21})
	})
}

func (s *Service) getHonorarium(ctx context.Context, companyID, id uuid.UUID) (Honorarium, error) {
	var h Honorarium
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT `+honorCols+` FROM honorarium_payments WHERE company_id=$1 AND id=$2`, companyID, id).Scan(honorDest(&h)...)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return h, ErrNotFound
	}
	return h, err
}

// honorariumJournalLines: beban honorarium (debit bruto) = utang PPh 21 (kredit) + kas/bank (kredit neto). Nominal dalam sen.
func honorariumJournalLines(h Honorarium, mapping map[string]string) ([]ias.JournalLine, error) {
	need := []struct {
		key    string
		amount int64
		debit  bool
		memo   string
	}{
		{"expense_honorarium", h.Gross, true, "Honorarium " + h.PayeeName + ": " + h.Description},
		{"payable_tax", h.PPh21, false, "Utang PPh 21 bukan pegawai " + h.BPNo},
		{"payable_net", h.Net, false, "Pembayaran honorarium " + h.PayeeName},
	}
	lines := []ias.JournalLine{}
	for _, n := range need {
		if n.amount <= 0 {
			continue
		}
		code := strings.TrimSpace(mapping[n.key])
		if code == "" {
			return nil, fmt.Errorf("%w: %s", ErrMapping, n.key)
		}
		l := ias.JournalLine{AccountCode: code, Memo: n.memo}
		if n.debit {
			l.Debit = n.amount * 100
		} else {
			l.Credit = n.amount * 100
		}
		lines = append(lines, l)
	}
	return lines, nil
}

// PostHonorariumToIAS mengirim jurnal honorarium sebagai draf ke IAS (ref HONOR/<bp_no>); gagal kirim dicatat di ias_error.
func (s *Service) PostHonorariumToIAS(ctx context.Context, companyID, accountID, id uuid.UUID) (Honorarium, error) {
	h, err := s.getHonorarium(ctx, companyID, id)
	if err != nil {
		return h, err
	}
	if h.IASStatus == "draft" || h.IASStatus == "posted" {
		return h, ErrInvalidState
	}
	iasClient, err := s.iasFor(ctx, companyID)
	if err != nil {
		return h, err
	}
	if iasClient == nil || !iasClient.Configured() {
		return h, ErrNotConfigured
	}
	mapping, err := s.GetMapping(ctx, companyID)
	if err != nil {
		return h, err
	}
	lines, err := honorariumJournalLines(h, mapping)
	if err != nil {
		return h, err
	}
	ref := "HONOR/" + h.BPNo
	j, postErr := iasClient.PostJournal(ctx, ias.JournalInput{Source: "eraya_hr", Ref: ref, Date: h.PaymentDate,
		Memo: "Honorarium " + h.PayeeName + " " + h.BPNo, Lines: lines})
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if postErr != nil {
			_, err := tx.Exec(ctx, `UPDATE honorarium_payments SET ias_status='failed', ias_ref=$3, ias_error=$4 WHERE company_id=$1 AND id=$2`, companyID, id, ref, postErr.Error())
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE honorarium_payments SET ias_status=$3, ias_ref=$4, ias_journal_id=$5, ias_error=NULL WHERE company_id=$1 AND id=$2`,
			companyID, id, j.Status, ref, j.ID); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "payroll.honorarium.post_to_ias", "honorarium_payment", id.String(), map[string]any{"ref": ref, "journal_id": j.ID})
	})
	if err == nil {
		err = postErr
	}
	if err != nil {
		return h, err
	}
	return s.getHonorarium(ctx, companyID, id)
}
