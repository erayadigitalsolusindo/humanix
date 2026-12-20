package payroll

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"testing"
	"time"
)

func TestVerifyWebhookSignature(t *testing.T) {
	secret := "whsec_test"
	body := []byte(`{"event":"journal.posted","detail":{"source":"eraya_hr","ref":"PAYROLL/2026-12/RUN-001"}}`)
	ts := strconv.FormatInt(1700000000, 10)
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(ts + "."))
	m.Write(body)
	sig := "t=" + ts + ",v1=" + hex.EncodeToString(m.Sum(nil))
	now := time.Unix(1700000010, 0)
	if !VerifyWebhookSignature(secret, sig, body, now) {
		t.Fatal("tanda tangan valid harus diterima")
	}
	if VerifyWebhookSignature("salah", sig, body, now) {
		t.Fatal("secret salah harus ditolak")
	}
	if VerifyWebhookSignature(secret, sig, append(body, ' '), now) {
		t.Fatal("body berubah harus ditolak")
	}
	if VerifyWebhookSignature(secret, sig, body, time.Unix(1700001000, 0)) {
		t.Fatal("timestamp kedaluwarsa harus ditolak")
	}
}

func TestBuildJournalLinesBalanced(t *testing.T) {
	run := Run{Period: "2026-12", RunNo: "RUN-001", GrossTotal: 7_000_000, PPhTotal: 100_000, NetTotal: 6_400_000}
	adv := parseUUIDPtr("11111111-1111-1111-1111-111111111111")
	items := []Item{{
		EarningsTotal: 7_000_000, DeductionsTotal: 500_000, PPh21: 100_000, NetPay: 6_400_000,
		Breakdown: []BreakdownItem{
			{Code: "GP", Kind: "earning", Amount: 7_000_000},
			{Code: "ALPA", Kind: "alpa", Amount: 250_000},
			{Code: "KSB", Kind: "kasbon", Amount: 250_000, AdvanceID: adv},
		},
	}}
	mapping := map[string]string{
		"expense_salary": "6101", "payable_tax": "2108", "payable_net": "1101",
		"receivable_loan": "1102", "payable_other": "2109",
	}
	lines, total, err := buildJournalLines(run, items, mapping)
	if err != nil {
		t.Fatal(err)
	}
	var debit, credit int64
	for _, l := range lines {
		debit += l.Debit
		credit += l.Credit
	}
	if debit != credit || debit != total || total != 7_000_000*100 {
		t.Fatalf("jurnal tidak seimbang: debit=%d kredit=%d total=%d", debit, credit, total)
	}
	// Tanpa mapping piutang kasbon harus gagal.
	delete(mapping, "receivable_loan")
	if _, _, err := buildJournalLines(run, items, mapping); err == nil {
		t.Fatal("mapping tidak lengkap harus ditolak")
	}

	// Data lama dengan take home pay terpotong nol tetap seimbang lewat baris piutang karyawan.
	clamped := Run{Period: "2026-11", RunNo: "RUN-001", GrossTotal: 7_121_387, PPhTotal: 89_017, NetTotal: 0}
	clampedItems := []Item{{
		EarningsTotal: 7_121_387, DeductionsTotal: 7_250_000, PPh21: 89_017, NetPay: 0,
		Breakdown: []BreakdownItem{
			{Code: "GP", Kind: "earning", Amount: 7_121_387},
			{Code: "PD", Kind: "deduction", Amount: 6_500_000},
			{Code: "KSB", Kind: "kasbon", Amount: 750_000, AdvanceID: adv},
		},
	}}
	fullMapping := map[string]string{
		"expense_salary": "6101", "payable_tax": "2108", "payable_net": "1101",
		"receivable_loan": "1102", "payable_other": "2109",
	}
	lines, _, err = buildJournalLines(clamped, clampedItems, fullMapping)
	if err != nil {
		t.Fatalf("jurnal data terpotong nol harus seimbang: %v", err)
	}
	debit, credit = 0, 0
	for _, l := range lines {
		debit += l.Debit
		credit += l.Credit
	}
	if debit != credit {
		t.Fatalf("tidak seimbang: debit=%d kredit=%d", debit, credit)
	}
}
