package payroll

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/integration/ias"
	"eraya-hr/backend/internal/platform/clock"
)

type CancelInput struct {
	Reason string `json:"reason"`
	// Recreate: langsung buat run draft koreksi untuk periode & jenis yang sama.
	Recreate bool `json:"recreate"`
}

type CancelResult struct {
	Cancelled  Run  `json:"cancelled"`
	Correction *Run `json:"correction"`
}

// reverseLines menukar debit/kredit jurnal payroll untuk jurnal balik.
func reverseLines(lines []ias.JournalLine) []ias.JournalLine {
	out := make([]ias.JournalLine, len(lines))
	for i, l := range lines {
		out[i] = ias.JournalLine{AccountCode: l.AccountCode, Debit: l.Credit, Credit: l.Debit, Memo: "Batal: " + l.Memo}
	}
	return out
}

// CancelRun membatalkan payroll final: cicilan kasbon dikembalikan, reimbursement kembali belum dibayar,
// slip tidak lagi tampil (semua laporan/slip/A1 hanya membaca run final). Bila jurnal sudah dikirim ke IAS,
// jurnal balik (debit/kredit ditukar) dikirim sebagai draf; kegagalan IAS dicatat dan bisa diulang lewat RetryReversal.
func (s *Service) CancelRun(ctx context.Context, companyID, accountID, runID uuid.UUID, in CancelInput) (CancelResult, error) {
	in.Reason = strings.TrimSpace(in.Reason)
	if in.Reason == "" || len(in.Reason) > 500 {
		return CancelResult{}, inputErr(map[string]string{"reason": "wajib diisi (maks 500 karakter)"})
	}
	var res CancelResult
	var run Run
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var err error
		run, err = scanRun(tx.QueryRow(ctx, `SELECT `+runCols+` FROM payroll_runs r WHERE r.company_id=$1 AND r.id=$2 FOR UPDATE`, companyID, runID))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if run.Status != "finalized" {
			return ErrInvalidState
		}
		rows, err := tx.Query(ctx, `SELECT breakdown FROM payroll_items WHERE company_id=$1 AND run_id=$2`, companyID, runID)
		if err != nil {
			return err
		}
		var raws [][]byte
		for rows.Next() {
			var raw []byte
			if err := rows.Scan(&raw); err != nil {
				rows.Close()
				return err
			}
			raws = append(raws, raw)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, raw := range raws {
			var bd []BreakdownItem
			_ = json.Unmarshal(raw, &bd)
			for _, b := range bd {
				if b.Kind == "kasbon" && b.AdvanceID != nil && b.Amount > 0 {
					if _, err := tx.Exec(ctx, `UPDATE cash_advances SET remaining = remaining + $3, status='active', updated_at=now()
						WHERE company_id=$1 AND id=$2 AND status IN ('active','paid')`, companyID, *b.AdvanceID, b.Amount); err != nil {
						return err
					}
				}
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE reimbursements SET paid_run_id=NULL, updated_at=now() WHERE company_id=$1 AND paid_run_id=$2`, companyID, runID); err != nil {
			return err
		}
		reversal := "none"
		if run.IASStatus == "draft" || run.IASStatus == "posted" {
			reversal = "failed" // diperbarui setelah jurnal balik terkirim
		}
		if _, err := tx.Exec(ctx, `UPDATE payroll_runs SET status='cancelled', cancelled_at=now(), cancelled_by=$3, cancel_reason=$4,
			reversal_ias_status=$5, reversal_ias_error=CASE WHEN $5='failed' THEN 'belum dikirim' END, updated_at=now() WHERE company_id=$1 AND id=$2`,
			companyID, runID, accountID, in.Reason, reversal); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "payroll.run.cancel", "payroll_run", runID.String(),
			map[string]any{"period": run.Period, "run_no": run.RunNo, "reason": in.Reason, "ias_status": run.IASStatus, "net_total": run.NetTotal})
	})
	if err != nil {
		return CancelResult{}, err
	}
	if run.IASStatus == "draft" || run.IASStatus == "posted" {
		_ = s.postReversal(ctx, companyID, accountID, runID) // galat tersimpan di reversal_ias_error
	}
	if in.Recreate {
		corr, err := s.CreateRun(ctx, companyID, accountID, RunInput{Period: run.Period, RunType: run.RunType, correctsRunID: &runID})
		if err != nil {
			return CancelResult{}, err
		}
		res.Correction = &corr
	}
	res.Cancelled, err = scanRunRow(ctx, s.pool, companyID, runID)
	return res, err
}

// RetryReversal mengirim ulang jurnal balik IAS untuk run batal yang gagal dikirim.
func (s *Service) RetryReversal(ctx context.Context, companyID, accountID, runID uuid.UUID) (Run, error) {
	run, err := scanRunRow(ctx, s.pool, companyID, runID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Run{}, ErrNotFound
	}
	if err != nil {
		return Run{}, err
	}
	if run.Status != "cancelled" || run.ReversalIASStatus != "failed" {
		return Run{}, ErrInvalidState
	}
	if err := s.postReversal(ctx, companyID, accountID, runID); err != nil {
		return Run{}, err
	}
	return scanRunRow(ctx, s.pool, companyID, runID)
}

func (s *Service) postReversal(ctx context.Context, companyID, accountID, runID uuid.UUID) error {
	fail := func(cause error) error {
		_ = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE payroll_runs SET reversal_ias_status='failed', reversal_ias_error=$3, updated_at=now() WHERE company_id=$1 AND id=$2`, companyID, runID, cause.Error())
			return err
		})
		return cause
	}
	iasClient, err := s.iasFor(ctx, companyID)
	if err != nil {
		return fail(err)
	}
	if !iasClient.Configured() {
		return fail(ErrNotConfigured)
	}
	detail, err := s.GetRun(ctx, companyID, runID)
	if err != nil {
		return fail(err)
	}
	mapping, err := s.GetMapping(ctx, companyID)
	if err != nil {
		return fail(err)
	}
	lines, _, err := buildJournalLines(detail.Run, detail.Items, mapping)
	if err != nil {
		return fail(err)
	}
	ref := s.journalRef(detail.Run) + "/BATAL"
	today := clock.Now().In(clock.Jakarta()).Format("2006-01-02")
	j, err := iasClient.PostJournal(ctx, ias.JournalInput{Source: "eraya_hr", Ref: ref, Date: today,
		Memo: "Pembatalan payroll " + detail.Run.Period + " " + detail.Run.RunNo + ": " + detail.Run.CancelReason, Lines: reverseLines(lines)})
	if err != nil {
		return fail(err)
	}
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE payroll_runs SET reversal_ias_status=$3, reversal_ias_ref=$4, reversal_ias_journal_id=$5, reversal_ias_error=NULL, updated_at=now()
			WHERE company_id=$1 AND id=$2`, companyID, runID, j.Status, ref, j.ID); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "payroll.run.reverse_ias", "payroll_run", runID.String(), map[string]any{"ref": ref, "journal_id": j.ID})
	})
}
