package payroll

import (
	"errors"
	"testing"
)

func TestPettyCashJournalLines(t *testing.T) {
	m := map[string]string{"petty_cash": "1-1102", "petty_cash_source": "1-1201", "expense_petty_cash": "6-1500"}
	top, err := pettyCashJournalLines(PettyCashTxn{Type: "topup", Amount: 500000, AccountName: "Kas", Description: "isi"}, m)
	if err != nil || len(top) != 2 || top[0].AccountCode != "1-1102" || top[0].Debit != 50000000 || top[1].AccountCode != "1-1201" || top[1].Credit != 50000000 {
		t.Fatalf("top up: %+v %v", top, err)
	}
	exp, err := pettyCashJournalLines(PettyCashTxn{Type: "expense", Amount: 25000}, m)
	if err != nil || exp[0].AccountCode != "6-1500" || exp[0].Debit != 2500000 || exp[1].AccountCode != "1-1102" || exp[1].Credit != 2500000 {
		t.Fatalf("pengeluaran: %+v %v", exp, err)
	}
	if _, err := pettyCashJournalLines(PettyCashTxn{Type: "topup", Amount: 1}, map[string]string{"petty_cash": "1"}); !errors.Is(err, ErrMapping) {
		t.Fatalf("mapping kurang harus galat: %v", err)
	}
}
