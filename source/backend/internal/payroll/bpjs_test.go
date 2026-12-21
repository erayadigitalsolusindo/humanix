package payroll

import "testing"

// Upah 15jt (di atas batas Kesehatan 12jt dan batas JP 10.547.400), terdaftar Kesehatan + Ketenagakerjaan.
func bpjsSample(period string) MonthlyInput {
	return MonthlyInput{
		Period: period, BaseSalary: 15_000_000,
		Earnings: []CalcEarning{{Code: "GP", Name: "Gaji Pokok", Amount: 13_000_000}, {Code: "TJ", Name: "Tunjangan Tetap", Amount: 2_000_000}},
		PTKP:     "TK/0", BPJSKes: true, BPJSTK: true, BPJS: DefaultBPJSSettings,
	}
}

func TestCalcBPJSRates(t *testing.T) {
	got := map[string]int64{}
	for _, b := range CalcBPJS(15_000_000, true, true, DefaultBPJSSettings, 0, false) {
		got[b.Kind+":"+b.Code] = b.Amount
	}
	want := map[string]int64{
		"bpjs:BPJS_KES": 120_000, "bpjs_company:BPJS_KES": 480_000, // 1% / 4% x 12jt (batas)
		"bpjs:JHT": 300_000, "bpjs_company:JHT": 555_000, // 2% / 3,7% x 15jt
		"bpjs:JP": 105_474, "bpjs_company:JP": 210_948, // 1% / 2% x 10.547.400 (batas)
		"bpjs_company:JKK": 36_000, "bpjs_company:JKM": 45_000, // 0,24% / 0,3%
	}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %d, ingin %d", k, got[k], v)
		}
	}
	if n := len(CalcBPJS(15_000_000, false, false, DefaultBPJSSettings, 0, false)); n != 0 {
		t.Fatalf("tanpa kepesertaan harus kosong, dapat %d", n)
	}
	if n := len(CalcBPJS(15_000_000, true, false, DefaultBPJSSettings, 0, false)); n != 2 {
		t.Fatalf("hanya Kesehatan harus 2 baris, dapat %d", n)
	}
}

func TestCalcMonthlyWithBPJS(t *testing.T) {
	res := CalcMonthly(bpjsSample("2026-11"))
	if res.EarningsTotal != 15_000_000 {
		t.Fatalf("bruto gaji = %d", res.EarningsTotal)
	}
	if res.DeductionsTotal != 525_474 {
		t.Fatalf("potongan BPJS karyawan = %d, ingin 525474", res.DeductionsTotal)
	}
	if res.BPJSCompany != 1_326_948 || res.BPJSPremium != 561_000 || res.PensionDeduction != 405_474 {
		t.Fatalf("company=%d premium=%d pension=%d", res.BPJSCompany, res.BPJSPremium, res.PensionDeduction)
	}
	// TER dihitung dari bruto + premi JKK/JKM/Kesehatan perusahaan.
	wantTax, _ := PPh21TER("A", 15_561_000)
	if res.PPh21 != wantTax {
		t.Fatalf("PPh = %d, ingin %d", res.PPh21, wantTax)
	}
	if res.NetPay != 15_000_000-525_474-wantTax {
		t.Fatalf("net = %d", res.NetPay)
	}
}

func TestPPh21DecemberPension(t *testing.T) {
	// 120jt - biaya jabatan 6jt - iuran JHT/JP 4,8jt = 109,2jt; PKP 55,2jt x 5% = 2.760.000
	if got := PPh21December("TK/0", 120_000_000, 4_800_000, 0); got != 2_760_000 {
		t.Fatalf("PPh Desember = %d, ingin 2760000", got)
	}
}

func TestDeductionCapKeepsNonDeductions(t *testing.T) {
	in := bpjsSample("2026-11")
	in.Deductions = []CalcDeduction{{Code: "PD", Name: "Potongan Lain", Amount: 50_000_000}}
	res := CalcMonthly(in)
	if res.NetPay != 0 || res.DeductionsTotal+res.PPh21 != res.EarningsTotal {
		t.Fatalf("net=%d potongan=%d pph=%d", res.NetPay, res.DeductionsTotal, res.PPh21)
	}
	var company int64
	for _, b := range res.Breakdown {
		if b.Kind == "bpjs_company" {
			company += b.Amount
		}
	}
	if company != res.BPJSCompany {
		t.Fatalf("porsi perusahaan ikut terpotong: %d != %d", company, res.BPJSCompany)
	}
}

func TestJournalWithBPJS(t *testing.T) {
	res := CalcMonthly(bpjsSample("2026-11"))
	run := Run{Period: "2026-11", RunNo: "RUN-001", GrossTotal: res.EarningsTotal, PPhTotal: res.PPh21, NetTotal: res.NetPay}
	items := []Item{{EarningsTotal: res.EarningsTotal, DeductionsTotal: res.DeductionsTotal, PPh21: res.PPh21, NetPay: res.NetPay, Breakdown: res.Breakdown}}
	mapping := map[string]string{
		"expense_salary": "6101", "payable_tax": "2108", "payable_net": "1101",
		"receivable_loan": "1102", "payable_other": "2109", "expense_bpjs": "6102", "payable_bpjs": "2110",
	}
	lines, total, err := buildJournalLines(run, items, mapping)
	if err != nil {
		t.Fatal(err)
	}
	byCode := map[string]int64{}
	for _, l := range lines {
		byCode[l.AccountCode] += l.Debit + l.Credit
	}
	if total != (15_000_000+1_326_948)*100 {
		t.Fatalf("total = %d", total)
	}
	if byCode["6102"] != 1_326_948*100 || byCode["2110"] != (525_474+1_326_948)*100 {
		t.Fatalf("baris BPJS: %v", byCode)
	}
	delete(mapping, "payable_bpjs")
	if _, _, err := buildJournalLines(run, items, mapping); err == nil {
		t.Fatal("tanpa mapping payable_bpjs harus gagal")
	}
}
