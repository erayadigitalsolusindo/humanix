package payroll

import "testing"

func TestCalcExtra(t *testing.T) {
	res := CalcExtra([]ExtraLine{{Code: "BONUS", Name: "Bonus", Amount: 10_000_000}, {Code: "CUTI", Name: "Sisa cuti", Amount: 2_000_000}}, "K/1")
	if res.EarningsTotal != 12_000_000 || len(res.Breakdown) != 2 {
		t.Fatalf("total/breakdown salah: %+v", res)
	}
	wantTax, _ := PPh21TER(TERCategory("K/1"), 12_000_000)
	if res.PPh21 != wantTax || res.NetPay != 12_000_000-wantTax || res.TERCategory != "B" {
		t.Fatalf("pph=%d mau %d, kategori %s", res.PPh21, wantTax, res.TERCategory)
	}
	if empty := CalcExtra(nil, "TK/0"); empty.PPh21 != 0 || empty.NetPay != 0 {
		t.Fatal("tanpa baris harus nol")
	}
}

func TestEncashAmount(t *testing.T) {
	if got := encashAmount(4.5, 6_000_000, 30); got != 900_000 {
		t.Fatalf("4,5 hari × 6 jt / 30 = %d", got)
	}
	if got := encashAmount(-1, 6_000_000, 30); got != 0 {
		t.Fatal("sisa negatif harus 0")
	}
}

func TestWithholderValidate(t *testing.T) {
	in := WithholderInput{Name: " Cabang Semarang ", NPWP: "01.234.567.8-901.000"}
	if err := in.validate(); err != nil || in.NPWP != "012345678901000" || in.Name != "Cabang Semarang" {
		t.Fatalf("validasi/normalisasi salah: %v %+v", err, in)
	}
	bad := WithholderInput{Name: "", NPWP: "123", SignerNPWP: "9"}
	err := bad.validate()
	ie, ok := err.(*InputError)
	if !ok || ie.Fields["name"] == "" || ie.Fields["npwp"] == "" || ie.Fields["signer_npwp"] == "" {
		t.Fatalf("harus menolak nama, npwp, signer_npwp: %v", err)
	}
}
