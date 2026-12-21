package payroll

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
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
	data, err := renderPayslipPDF("RS Contoh", it, PayslipLayout{})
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

// HR-PR-08: slip dengan logo, kop, kaki, dan tanda tangan tetap terbentuk; gambar rusak diabaikan.
func TestRenderPayslipPDFLayout(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 40, 20))
	img.Set(1, 1, color.RGBA{R: 200, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	pngURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
	it := samplePayslip()
	it.PPhDTP = it.PPh21
	plain, err := renderPayslipPDF("RS Contoh", it, PayslipLayout{})
	if err != nil {
		t.Fatal(err)
	}
	full, err := renderPayslipPDF("RS Contoh", it, PayslipLayout{Logo: pngURL, HeaderText: "Jl. Contoh No. 1, Semarang", FooterText: "Rahasia", SignerName: "Dewi", SignerTitle: "Manajer SDM", Signature: pngURL})
	if err != nil || !bytes.HasPrefix(full, []byte("%PDF")) || len(full) <= len(plain) {
		t.Fatalf("slip berlayout: len=%d (polos %d) err=%v", len(full), len(plain), err)
	}
	if _, err := renderPayslipPDF("RS Contoh", it, PayslipLayout{Logo: "data:image/png;base64,AAAA"}); err != nil {
		t.Fatalf("logo rusak tidak boleh menggagalkan slip: %v", err)
	}
	if e := map[string]string{}; func() bool { validImage(e, "logo", "data:image/gif;base64,R0lG"); return e["logo"] == "" }() {
		t.Fatal("GIF harus ditolak")
	}
}
