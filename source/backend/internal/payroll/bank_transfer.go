package payroll

import (
	"context"
	"errors"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/db"
)

// BankTransferItem: satu penerima transfer gaji untuk run payroll final.
type BankTransferItem struct {
	EmployeeID      uuid.UUID `json:"employee_id"`
	EmployeeName    string    `json:"employee_name"`
	BankName        string    `json:"bank_name"`
	BankAccountNo   string    `json:"bank_account_no"`
	BankAccountName string    `json:"bank_account_name"`
	Amount          int64     `json:"amount"`
	Complete        bool      `json:"complete"`
}

// BankTransferResult: daftar transfer bank satu run payroll.
type BankTransferResult struct {
	RunID        uuid.UUID          `json:"run_id"`
	Period       string             `json:"period"`
	RunNo        string             `json:"run_no"`
	Status       string             `json:"status"`
	Items        []BankTransferItem `json:"items"`
	Total        int64              `json:"total"`
	MissingCount int                `json:"missing_count"`
}

func (s *Service) BankTransfer(ctx context.Context, companyID, runID uuid.UUID) (BankTransferResult, error) {
	res := BankTransferResult{RunID: runID, Items: []BankTransferItem{}}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT period, run_no, status FROM payroll_runs WHERE company_id=$1 AND id=$2`, companyID, runID).
			Scan(&res.Period, &res.RunNo, &res.Status)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if res.Status != "finalized" {
			return ErrInvalidState
		}
		rows, err := tx.Query(ctx, `SELECT i.employee_id, i.employee_name, COALESCE(e.bank_name,''), COALESCE(e.bank_account_no,''), COALESCE(e.bank_account_name,''), i.net_pay
			FROM payroll_items i LEFT JOIN employees e ON e.id=i.employee_id
			WHERE i.company_id=$1 AND i.run_id=$2 AND i.net_pay > 0
			ORDER BY i.employee_name`, companyID, runID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var it BankTransferItem
			if err := rows.Scan(&it.EmployeeID, &it.EmployeeName, &it.BankName, &it.BankAccountNo, &it.BankAccountName, &it.Amount); err != nil {
				return err
			}
			it.Complete = it.BankName != "" && it.BankAccountNo != ""
			if !it.Complete {
				res.MissingCount++
			}
			res.Total += it.Amount
			res.Items = append(res.Items, it)
		}
		return rows.Err()
	})
	return res, err
}

// bankTransferRows menyusun baris ekspor: no, bank, no rekening, nama penerima, nominal, keterangan.
func bankTransferRows(res BankTransferResult) [][]string {
	rows := make([][]string, 0, len(res.Items))
	for i, it := range res.Items {
		accName := it.BankAccountName
		if accName == "" {
			accName = it.EmployeeName
		}
		rows = append(rows, []string{
			strconv.Itoa(i + 1), it.BankName, it.BankAccountNo, accName, int64s(it.Amount), "Gaji " + res.Period,
		})
	}
	return rows
}
