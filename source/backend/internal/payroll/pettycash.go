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
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/integration/ias"
	"eraya-hr/backend/internal/platform/clock"
	"eraya-hr/backend/internal/platform/validate"
)

// PettyCashAccount: dompet kas kecil (mis. per cabang / pemegang kas).
type PettyCashAccount struct {
	ID             uuid.UUID `json:"id"`
	Name           string    `json:"name"`
	Custodian      string    `json:"custodian"`
	OpeningBalance int64     `json:"opening_balance"`
	Balance        int64     `json:"balance"`
	IsActive       bool      `json:"is_active"`
	CreatedAt      time.Time `json:"created_at"`
}

type PettyCashAccountInput struct {
	Name           string `json:"name"`
	Custodian      string `json:"custodian"`
	OpeningBalance int64  `json:"opening_balance"`
}

type PettyCashTxn struct {
	ID          uuid.UUID `json:"id"`
	AccountID   uuid.UUID `json:"account_id"`
	AccountName string    `json:"account_name"`
	Type        string    `json:"type"` // topup | expense
	Date        string    `json:"date"`
	Category    string    `json:"category"`
	Description string    `json:"description"`
	Amount      int64     `json:"amount"`
	CreatedAt   time.Time `json:"created_at"`
	// Jurnal IAS: none | draft | posted | reversed | failed.
	IASStatus string `json:"ias_status"`
	IASRef    string `json:"ias_ref,omitempty"`
	IASError  string `json:"ias_error,omitempty"`
}

type PettyCashTxnInput struct {
	Type        string `json:"type"`
	Date        string `json:"date"`
	Category    string `json:"category"`
	Description string `json:"description"`
	Amount      int64  `json:"amount"`
}

func (s *Service) ListPettyCashAccounts(ctx context.Context, companyID uuid.UUID) ([]PettyCashAccount, error) {
	out := []PettyCashAccount{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT a.id, a.name, COALESCE(a.custodian,''), a.opening_balance,
			a.opening_balance + COALESCE((SELECT SUM(CASE WHEN t.type='topup' THEN t.amount ELSE -t.amount END)
				FROM petty_cash_transactions t WHERE t.company_id=a.company_id AND t.account_id=a.id),0),
			a.is_active, a.created_at
			FROM petty_cash_accounts a WHERE a.company_id=$1 ORDER BY a.is_active DESC, a.name`, companyID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var a PettyCashAccount
			if err := rows.Scan(&a.ID, &a.Name, &a.Custodian, &a.OpeningBalance, &a.Balance, &a.IsActive, &a.CreatedAt); err != nil {
				return err
			}
			out = append(out, a)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) CreatePettyCashAccount(ctx context.Context, companyID, actor uuid.UUID, in PettyCashAccountInput) (PettyCashAccount, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Custodian = strings.TrimSpace(in.Custodian)
	e := validate.Errors{}
	validate.Required(e, "name", in.Name)
	validate.MaxLen(e, "name", in.Name, 100)
	validate.MaxLen(e, "custodian", in.Custodian, 100)
	if in.OpeningBalance < 0 {
		e.Add("opening_balance", "tidak boleh negatif")
	}
	if !e.OK() {
		return PettyCashAccount{}, &InputError{Fields: e}
	}
	var a PettyCashAccount
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `INSERT INTO petty_cash_accounts (company_id, name, custodian, opening_balance)
			VALUES ($1,$2,NULLIF($3,''),$4)
			RETURNING id, name, COALESCE(custodian,''), opening_balance, opening_balance, is_active, created_at`,
			companyID, in.Name, in.Custodian, in.OpeningBalance).Scan(
			&a.ID, &a.Name, &a.Custodian, &a.OpeningBalance, &a.Balance, &a.IsActive, &a.CreatedAt)
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &actor, "pettycash.account.create", "petty_cash_account", a.ID.String(), map[string]any{"name": a.Name})
	})
	if isUnique(err) {
		return PettyCashAccount{}, ErrConflict
	}
	return a, err
}

func (s *Service) ListPettyCashTxns(ctx context.Context, companyID uuid.UUID, accountID *uuid.UUID, from, to string) ([]PettyCashTxn, error) {
	from, to = strings.TrimSpace(from), strings.TrimSpace(to)
	e := validate.Errors{}
	for field, v := range map[string]string{"from": from, "to": to} {
		if v != "" {
			if _, err := time.Parse("2006-01-02", v); err != nil {
				e.Add(field, "format YYYY-MM-DD")
			}
		}
	}
	if !e.OK() {
		return nil, &InputError{Fields: e}
	}
	out := []PettyCashTxn{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		where := `t.company_id=$1`
		args := []any{companyID}
		add := func(v any) string {
			args = append(args, v)
			return "$" + itoa(len(args))
		}
		if accountID != nil {
			where += " AND t.account_id=" + add(*accountID)
		}
		if from != "" {
			where += " AND t.txn_date >= " + add(from) + "::date"
		}
		if to != "" {
			where += " AND t.txn_date <= " + add(to) + "::date"
		}
		rows, err := tx.Query(ctx, `SELECT `+pettyTxnCols+`
			FROM petty_cash_transactions t JOIN petty_cash_accounts a ON a.id=t.account_id
			WHERE `+where+` ORDER BY t.txn_date DESC, t.created_at DESC LIMIT 500`, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var t PettyCashTxn
			if err := rows.Scan(pettyTxnDest(&t)...); err != nil {
				return err
			}
			out = append(out, t)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) CreatePettyCashTxn(ctx context.Context, companyID, actor, acctID uuid.UUID, in PettyCashTxnInput) (PettyCashTxn, error) {
	in.Type = strings.TrimSpace(in.Type)
	in.Date = strings.TrimSpace(in.Date)
	in.Category = strings.TrimSpace(in.Category)
	in.Description = strings.TrimSpace(in.Description)
	e := validate.Errors{}
	if in.Type != "topup" && in.Type != "expense" {
		e.Add("type", "pilih topup atau expense")
	}
	if in.Date == "" {
		in.Date = clock.Now().In(clock.Jakarta()).Format("2006-01-02")
	} else if _, err := time.Parse("2006-01-02", in.Date); err != nil {
		e.Add("date", "format YYYY-MM-DD")
	}
	validate.MaxLen(e, "category", in.Category, 60)
	validate.Required(e, "description", in.Description)
	validate.MaxLen(e, "description", in.Description, 300)
	if in.Amount <= 0 {
		e.Add("amount", "harus lebih dari 0")
	}
	if !e.OK() {
		return PettyCashTxn{}, &InputError{Fields: e}
	}
	var t PettyCashTxn
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var acctName string
		var active bool
		var balance int64
		err := tx.QueryRow(ctx, `SELECT a.name, a.is_active,
			a.opening_balance + COALESCE((SELECT SUM(CASE WHEN x.type='topup' THEN x.amount ELSE -x.amount END)
				FROM petty_cash_transactions x WHERE x.company_id=a.company_id AND x.account_id=a.id),0)
			FROM petty_cash_accounts a WHERE a.company_id=$1 AND a.id=$2 FOR UPDATE OF a`, companyID, acctID).Scan(&acctName, &active, &balance)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if !active {
			return ErrInvalidState
		}
		if in.Type == "expense" && in.Amount > balance {
			return ErrInsufficientBalance
		}
		err = tx.QueryRow(ctx, `INSERT INTO petty_cash_transactions (company_id, account_id, type, txn_date, category, description, amount, created_by)
			VALUES ($1,$2,$3,$4::date,$5,$6,$7,$8)
			RETURNING id, to_char(txn_date,'YYYY-MM-DD'), category, description, amount, created_at`,
			companyID, acctID, in.Type, in.Date, in.Category, in.Description, in.Amount, actor).Scan(
			&t.ID, &t.Date, &t.Category, &t.Description, &t.Amount, &t.CreatedAt)
		if err != nil {
			return err
		}
		t.AccountID, t.AccountName, t.Type, t.IASStatus = acctID, acctName, in.Type, "none"
		return activity.Log(ctx, tx, companyID, &actor, "pettycash.txn.create", "petty_cash_transaction", t.ID.String(),
			map[string]any{"account_id": acctID, "type": t.Type, "amount": t.Amount})
	})
	return t, err
}

const pettyTxnCols = `t.id, t.account_id, a.name, t.type, to_char(t.txn_date,'YYYY-MM-DD'), t.category, t.description, t.amount, t.created_at,
	t.ias_status, COALESCE(t.ias_ref,''), COALESCE(t.ias_error,'')`

func pettyTxnDest(t *PettyCashTxn) []any {
	return []any{&t.ID, &t.AccountID, &t.AccountName, &t.Type, &t.Date, &t.Category, &t.Description, &t.Amount, &t.CreatedAt,
		&t.IASStatus, &t.IASRef, &t.IASError}
}

// pettyCashJournalLines: top up = debit kas kecil, kredit bank/kas sumber; pengeluaran = debit beban kas kecil,
// kredit kas kecil. Nominal dalam sen.
func pettyCashJournalLines(t PettyCashTxn, mapping map[string]string) ([]ias.JournalLine, error) {
	debitKey, creditKey := "expense_petty_cash", "petty_cash"
	if t.Type == "topup" {
		debitKey, creditKey = "petty_cash", "petty_cash_source"
	}
	memo := t.AccountName + ": " + t.Description
	lines := []ias.JournalLine{}
	for _, k := range []string{debitKey, creditKey} {
		code := strings.TrimSpace(mapping[k])
		if code == "" {
			return nil, fmt.Errorf("%w: %s", ErrMapping, k)
		}
		l := ias.JournalLine{AccountCode: code, Memo: memo}
		if k == debitKey {
			l.Debit = t.Amount * 100
		} else {
			l.Credit = t.Amount * 100
		}
		lines = append(lines, l)
	}
	return lines, nil
}

// PostPettyCashToIAS mengirim jurnal satu mutasi kas kecil sebagai draf ke IAS (ref KASKECIL/<id>).
func (s *Service) PostPettyCashToIAS(ctx context.Context, companyID, accountID, id uuid.UUID) (PettyCashTxn, error) {
	var t PettyCashTxn
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT `+pettyTxnCols+` FROM petty_cash_transactions t JOIN petty_cash_accounts a ON a.id=t.account_id
			WHERE t.company_id=$1 AND t.id=$2`, companyID, id).Scan(pettyTxnDest(&t)...)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return t, ErrNotFound
	}
	if err != nil {
		return t, err
	}
	if t.IASStatus == "draft" || t.IASStatus == "posted" {
		return t, ErrInvalidState
	}
	iasClient, err := s.iasFor(ctx, companyID)
	if err != nil {
		return t, err
	}
	if iasClient == nil || !iasClient.Configured() {
		return t, ErrNotConfigured
	}
	mapping, err := s.GetMapping(ctx, companyID)
	if err != nil {
		return t, err
	}
	lines, err := pettyCashJournalLines(t, mapping)
	if err != nil {
		return t, err
	}
	ref := "KASKECIL/" + t.ID.String()
	label := "Pengeluaran"
	if t.Type == "topup" {
		label = "Top up"
	}
	j, postErr := iasClient.PostJournal(ctx, ias.JournalInput{Source: "eraya_hr", Ref: ref, Date: t.Date,
		Memo: "Kas kecil " + t.AccountName + " - " + label + ": " + t.Description, Lines: lines})
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if postErr != nil {
			_, err := tx.Exec(ctx, `UPDATE petty_cash_transactions SET ias_status='failed', ias_ref=$3, ias_error=$4 WHERE company_id=$1 AND id=$2`,
				companyID, id, ref, postErr.Error())
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE petty_cash_transactions SET ias_status=$3, ias_ref=$4, ias_journal_id=$5, ias_error=NULL WHERE company_id=$1 AND id=$2`,
			companyID, id, j.Status, ref, j.ID); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "pettycash.txn.post_to_ias", "petty_cash_transaction", id.String(),
			map[string]any{"ref": ref, "journal_id": j.ID})
	})
	if err == nil {
		err = postErr
	}
	if err != nil {
		return t, err
	}
	t.IASStatus, t.IASRef, t.IASError = j.Status, ref, ""
	return t, nil
}
