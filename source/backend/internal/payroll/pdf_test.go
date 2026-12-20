package payroll

import (
	"bytes"
	"strings"
	"testing"
)

func samplePayslip() Item {
	slip := "SLIP/202611/RUN-001/001"
	return Item{
		EmployeeName:    "Siti/Nur'Aini — S.Pd",
		PositionName:    "Perawat",
		DepartmentName:  "Rawat Inap",
		Period:          "2026-11",
		RunType:         "monthly",
		EarningsTotal:   7_121_387,
		DeductionsTotal: 7_250_000,
		PPh21:           89_017,
		NetPay:          0,
		PTKPStatus:      "TK/0",
		TERCategory:     "A",
		TERRate:         1.25,
		SlipNo:          &slip,
		Breakdown: []BreakdownItem{
			{Code: "GP", Name: "Gaji Pokok", Kind: "earning", Amount: 6_000_000},
			{Code: "TJ", Name: "Tunjangan Tetap", Kind: "earning", Amount: 1_000_000},
			{Code: "LM", Name: "Uang Lembur", Kind: "overtime", Amount: 121_387},
			{Code: "KSB", Name: "Cicilan kasbon", Kind: "kasbon", Amount: 750_000, Note: "Kasbon awal"},
			{Code: "PD", Name: "Potongan Lain", Kind: "deduction", Amount: 6_500_000},
		},
	}
}

func TestRenderPayslipPDF(t *testing.T) {
	it := samplePayslip()
	data, err := renderPayslipPDF("RS Contoh", it)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Fatal("keluaran bukan PDF")
	}
	if len(data) < 1000 {
		t.Fatalf("PDF terlalu kecil: %d byte", len(data))
	}
}

func TestPayslipDeductionAndPPhLabel(t *testing.T) {
	it := samplePayslip()
	if got, want := payslipTotalDeductions(it), int64(7_339_017); got != want {
		t.Fatalf("total potongan = %d, ingin %d", got, want)
	}
	if got := payslipPPhLabel(it); got != "PPh 21 (TER 1.25%)" {
		t.Fatalf("label PPh TER = %q", got)
	}
	// Masa Desember memakai Pasal 17 (TERRate 0) dan masa THR memakai TER.
	dec := samplePayslip()
	dec.Period, dec.RunType, dec.TERRate = "2026-12", "monthly", 0
	if got := payslipPPhLabel(dec); got != "PPh 21 (Pasal 17)" {
		t.Fatalf("label PPh Desember = %q", got)
	}
	thr := samplePayslip()
	thr.Period, thr.RunType, thr.TERRate = "2026-12", "thr", 0
	if got := payslipPPhLabel(thr); got != "PPh 21" {
		t.Fatalf("label PPh THR = %q", got)
	}
}

func TestPayslipFilenameSafe(t *testing.T) {
	it := samplePayslip()
	name := payslipFilename(it)
	if !strings.HasSuffix(name, ".pdf") || strings.ContainsAny(name, `/\ :"'—`) {
		t.Fatalf("nama file tidak aman: %q", name)
	}
	if name != "slip-gaji-2026-11-Siti-Nur-Aini-S.Pd.pdf" {
		t.Fatalf("nama file tak terduga: %q", name)
	}
	empty := Item{Period: "2026-11"}
	if got := payslipFilename(empty); got != "slip-gaji-2026-11.pdf" {
		t.Fatalf("nama file tanpa slip = %q", got)
	}
}
