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
