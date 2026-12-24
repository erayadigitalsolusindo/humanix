package payroll

import (
	"testing"
	"time"
)

func TestCalcMonthlyBasic(t *testing.T) {
	in := MonthlyInput{
		Period:     "2026-11",
		BaseSalary: 6_000_000,
		Earnings: []CalcEarning{
			{Code: "GP", Name: "Gaji Pokok", Amount: 6_000_000},
			{Code: "TJ", Name: "Tunjangan Tetap", Amount: 1_000_000},
		},
		Overtime:   500_000,
		Deductions: []CalcDeduction{{Code: "PD", Name: "Potongan Lain", Amount: 100_000}},
		Kasbon:     []CalcDeduction{{Code: "KSB", Name: "Cicilan kasbon", Amount: 250_000, AdvanceID: "11111111-1111-1111-1111-111111111111"}},
		AlpaDays:   1,
		Workdays:   22,
		PTKP:       "TK/0",
	}
	res := CalcMonthly(in)
	if res.EarningsTotal != 7_500_000 {
		t.Fatalf("earnings = %d", res.EarningsTotal)
	}
	// alpa = round(6.000.000 / 22) = 272727; total potongan = 272727 + 100000 + 250000
	if res.DeductionsTotal != 622_727 {
		t.Fatalf("deductions = %d, ingin 622727", res.DeductionsTotal)
	}
	// TER kategori A bruto 7.500.000 = 1,25% => 93.750
	if res.PPh21 != 93_750 || res.TERRate != 1.25 {
		t.Fatalf("pph = %d rate = %v", res.PPh21, res.TERRate)
	}
	if res.NetPay != 7_500_000-622_727-93_750 {
		t.Fatalf("net = %d", res.NetPay)
	}
}

func TestCalcMonthlyDeductionCap(t *testing.T) {
	res := CalcMonthly(MonthlyInput{
		Period: "2026-11", BaseSalary: 6_000_000,
		Earnings:   []CalcEarning{{Code: "GP", Name: "Gaji Pokok", Amount: 6_000_000}},
		Deductions: []CalcDeduction{{Code: "PD", Name: "Potongan Lain", Amount: 9_000_000}},
		Kasbon:     []CalcDeduction{{Code: "KSB", Name: "Cicilan kasbon", Amount: 500_000, AdvanceID: "11111111-1111-1111-1111-111111111111"}},
		PTKP:       "TK/0",
	})
	if res.NetPay != 0 {
		t.Fatalf("net = %d, ingin 0", res.NetPay)
	}
	if res.DeductionsTotal+res.PPh21 != res.EarningsTotal {
		t.Fatalf("potongan %d + PPh %d != bruto %d", res.DeductionsTotal, res.PPh21, res.EarningsTotal)
	}
	var sum int64
	for _, b := range res.Breakdown {
		if b.Kind != "earning" && b.Kind != "overtime" {
			sum += b.Amount
		}
	}
	if sum != res.DeductionsTotal {
		t.Fatalf("jumlah breakdown potongan %d != total %d", sum, res.DeductionsTotal)
	}
}

func TestCalcMonthlyDecember(t *testing.T) {
	res := CalcMonthly(MonthlyInput{
		Period: "2026-12", BaseSalary: 10_000_000,
		Earnings: []CalcEarning{{Code: "GP", Name: "Gaji Pokok", Amount: 10_000_000}},
		PTKP:     "TK/0", YTDGross: 110_000_000, YTDPPh: 2_366_667,
	})
	// Setahun 120jt; biaya jabatan 6jt; net 114jt; PKP 60jt; PPh 3jt; Desember = 3jt - 2.366.667 = 633.333
	if res.PPh21 != 633_333 {
		t.Fatalf("PPh Desember = %d, ingin 633333", res.PPh21)
	}
}

func TestThrAndOvertime(t *testing.T) {
	join := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC)
	if got := ThrAmount(6_000_000, join, end); got != 2_500_000 {
		t.Fatalf("THR 5 bulan = %d, ingin 2500000", got)
	}
	full := time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC)
	if got := ThrAmount(6_000_000, join, full); got != 6_000_000 {
		t.Fatalf("THR >=12 bulan = %d, ingin 6000000", got)
	}
	res := CalcTHR("2026-03", 6_000_000, join, end, "TK/0")
	if res.EarningsTotal != 2_500_000 || res.PPh21 != 0 || res.NetPay != 2_500_000 {
		t.Fatalf("CalcTHR = %+v", res)
	}
	// Lembur 2 jam, gaji 5.200.000 (upah sejam = gaji/173): 3,5 x 5.200.000/173 = 105.202
	if got := OvertimePay(5_200_000, 2); got != 105_202 {
		t.Fatalf("OvertimePay = %d, ingin 105202", got)
	}
}

func TestAdvancePercent(t *testing.T) {
	// Cicilan gabungan 1.300.000 dari gaji pokok 5.200.000 = 25%.
	if got := advancePercent(1_300_000, 5_200_000); got != 25 {
		t.Fatalf("advancePercent = %v, ingin 25", got)
	}
	if got := advancePercent(1_000_000, 3_000_000); got != 33.3 {
		t.Fatalf("advancePercent = %v, ingin 33.3", got)
	}
	if got := advancePercent(500_000, 0); got != 0 {
		t.Fatalf("gaji kosong harus 0, dapat %v", got)
	}
}

// bpjsBy merangkum breakdown BPJS per kind:code.
func bpjsBy(bd []BreakdownItem) map[string]int64 {
	got := map[string]int64{}
	for _, b := range bd {
		if b.Kind == "bpjs" || b.Kind == "bpjs_company" {
			got[b.Kind+":"+b.Code] += b.Amount
		}
	}
	return got
}

func TestCalcMonthlyBPJSMinWage(t *testing.T) {
	// Upah 3jt di bawah UMK 4jt: iuran dihitung dari 4jt, gaji & bruto tetap 3jt.
	s := DefaultBPJSSettings
	s.MinWage = 4_000_000
	res := CalcMonthly(MonthlyInput{Period: "2026-11", BaseSalary: 3_000_000,
		Earnings: []CalcEarning{{Code: "GP", Name: "Gaji Pokok", Amount: 3_000_000}},
		PTKP:     "TK/0", BPJSKes: true, BPJSTK: true, BPJS: s})
	got := bpjsBy(res.Breakdown)
	if got["bpjs:BPJS_KES"] != 40_000 || got["bpjs:JHT"] != 80_000 || got["bpjs:JP"] != 40_000 || got["bpjs_company:JKM"] != 12_000 {
		t.Fatalf("iuran tidak dari UMK: %v", got)
	}
	if res.EarningsTotal != 3_000_000 || res.DeductionsTotal != 160_000 {
		t.Fatalf("bruto=%d potongan=%d", res.EarningsTotal, res.DeductionsTotal)
	}
}

func TestCalcMonthlyBPJSFamily(t *testing.T) {
	// 2 anggota keluarga tambahan x 1% x 12jt (batas Kesehatan) = 240.000, potongan karyawan, bukan pengurang neto pensiun.
	in := bpjsSample("2026-11")
	in.BPJSFamily = 2
	res := CalcMonthly(in)
	if got := bpjsBy(res.Breakdown)["bpjs:"+BPJSKesFamily]; got != 240_000 {
		t.Fatalf("iuran keluarga = %d, ingin 240000", got)
	}
	if res.DeductionsTotal != 525_474+240_000 || res.PensionDeduction != 405_474 {
		t.Fatalf("potongan=%d pensiun=%d", res.DeductionsTotal, res.PensionDeduction)
	}
	if r := bpjsRowFrom(res.Breakdown); r.KesFamily != 240_000 || r.TotalEmp != 765_474 || !r.JKPEligible {
		t.Fatalf("rekap = %+v", r)
	}
}

func TestCalcMonthlyJPAgeLimit(t *testing.T) {
	in := bpjsSample("2026-11")
	// Lahir 1 Des 1967: per 1 Nov 2026 baru 58 → JP masih diiur (batas default 59).
	birth := time.Date(1967, 12, 1, 0, 0, 0, 0, time.UTC)
	in.BirthDate = &birth
	if got := bpjsBy(CalcMonthly(in).Breakdown); got["bpjs:JP"] != 105_474 || got["bpjs_company:JP"] != 210_948 {
		t.Fatalf("JP sebelum usia pensiun harus diiur: %v", got)
	}
	// Desember: sudah 59 per 1 Des → JP berhenti (karyawan & perusahaan), JHT tetap.
	in.Period = "2026-12"
	res := CalcMonthly(in)
	got := bpjsBy(res.Breakdown)
	if got["bpjs:JP"] != 0 || got["bpjs_company:JP"] != 0 || got["bpjs:JHT"] != 300_000 {
		t.Fatalf("JP lewat usia pensiun: %v", got)
	}
	if res.PensionDeduction != 300_000 {
		t.Fatalf("pensiun = %d", res.PensionDeduction)
	}
}

// PPh 21 bukan pegawai: 50% bruto × Pasal 17, kumulatif per penerima setahun.
func TestHonorariumTax(t *testing.T) {
	dpp, tax := honorariumTax(10_000_000, 0)
	if dpp != 5_000_000 || tax != 250_000 {
		t.Fatalf("pertama: dpp=%d tax=%d", dpp, tax)
	}
	// DPP kumulatif 58 jt + 5 jt melewati 60 jt: 2 jt × 5% + 3 jt × 15%.
	if _, tax := honorariumTax(10_000_000, 58_000_000); tax != 100_000+450_000 {
		t.Fatalf("lintas lapisan: %d", tax)
	}
}

// Komponen tanpa centang "Kena pajak" tetap dibayar tetapi tidak masuk bruto PPh (TER, Desember, PPh 26).
func TestCalcMonthlyNonTaxable(t *testing.T) {
	in := MonthlyInput{Period: "2026-11", BaseSalary: 10_000_000, PTKP: "TK/0", Earnings: []CalcEarning{
		{Code: "GP", Name: "Gaji Pokok", Amount: 10_000_000},
		{Code: "TR", Name: "Transport", Amount: 2_000_000, NonTaxable: true},
	}}
	for name, set := range map[string]func(*MonthlyInput){
		"ter":      func(*MonthlyInput) {},
		"desember": func(m *MonthlyInput) { m.Period, m.YTDGross = "2026-12", 110_000_000 },
		"pph26":    func(m *MonthlyInput) { m.NonResident, m.PPh26Rate = true, 20 },
	} {
		with := in
		set(&with)
		without := with
		without.Earnings = in.Earnings[:1]
		a, b := CalcMonthly(with), CalcMonthly(without)
		if a.PPh21 != b.PPh21 || b.PPh21 <= 0 {
			t.Errorf("%s: pph = %d, tanpa komponen = %d", name, a.PPh21, b.PPh21)
		}
		if a.NonTaxable != 2_000_000 || a.EarningsTotal != 12_000_000 || a.NetPay != b.NetPay+2_000_000 {
			t.Errorf("%s: %+v", name, a)
		}
	}
}
