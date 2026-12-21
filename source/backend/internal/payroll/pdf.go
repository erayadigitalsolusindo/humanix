package payroll

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/go-pdf/fpdf"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/money"
)

// PayslipPDF membuat PDF slip gaji (A4) beserta nama file.
func (s *Service) PayslipPDF(ctx context.Context, companyID, itemID uuid.UUID) ([]byte, string, error) {
	it, err := s.GetPayslip(ctx, companyID, itemID)
	if err != nil {
		return nil, "", err
	}
	var companyName string
	_ = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT name FROM companies WHERE id=$1`, companyID).Scan(&companyName)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	})
	data, err := renderPayslipPDF(companyName, it)
	if err != nil {
		return nil, "", err
	}
	return data, payslipFilename(it), nil
}

// payslipTotalDeductions menjumlahkan potongan di kolom kanan slip (potongan lain + PPh 21).
func payslipTotalDeductions(it Item) int64 {
	return it.DeductionsTotal + it.PPh21
}

// payslipPPhLabel memberi label tarif PPh 21 yang dipakai pada slip.
func payslipPPhLabel(it Item) string {
	if it.TERRate > 0 {
		return fmt.Sprintf("PPh 21 (TER %.2f%%)", it.TERRate)
	}
	if it.RunType == "monthly" && strings.HasSuffix(it.Period, "-12") {
		return "PPh 21 (Pasal 17)"
	}
	return "PPh 21"
}

// safeFilename membuang karakter yang tidak aman dari nama file unduhan.
func safeFilename(s string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '_' {
			b.WriteRune(r)
			lastDash = false
			continue
		}
		if !lastDash && b.Len() > 0 {
			b.WriteByte('-')
			lastDash = true
		}
	}
	out := strings.Trim(b.String(), "-.")
	if out == "" {
		out = "slip-gaji"
	}
	if len(out) > 80 {
		out = strings.TrimRight(out[:80], "-.")
	}
	return out
}

func payslipFilename(it Item) string {
	base := "slip-gaji-" + it.Period
	if it.SlipNo != nil && strings.TrimSpace(*it.SlipNo) != "" {
		base = "slip-gaji-" + it.Period + "-" + it.EmployeeName
	}
	return safeFilename(base) + ".pdf"
}

// pdfText mengganti karakter di luar font inti PDF (cp1252) agar tidak rusak.
func pdfText(s string) string {
	r := strings.NewReplacer("\u2014", "-", "\u2013", "-", "\u2019", "'", "\u2018", "'", "\u201c", "\"", "\u201d", "\"")
	return r.Replace(s)
}

// fitText memotong teks agar muat di lebar sel (mm).
func fitText(pdf *fpdf.Fpdf, s string, width float64) string {
	s = pdfText(s)
	if pdf.GetStringWidth(s) <= width {
		return s
	}
	const ellipsis = "..."
	for len(s) > 0 && pdf.GetStringWidth(s+ellipsis) > width {
		runes := []rune(s)
		s = string(runes[:len(runes)-1])
	}
	return strings.TrimSpace(s) + ellipsis
}

func renderPayslipPDF(companyName string, it Item) ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(18, 18, 18)
	pdf.SetTitle("Slip Gaji "+it.Period+" "+it.EmployeeName, true)
	pdf.SetCreator("Eraya HR", true)
	pdf.AddPage()
	pdf.SetFont("Helvetica", "B", 16)
	pdf.Cell(0, 8, fitText(pdf, companyName, 174))
	pdf.Ln(8)
	pdf.SetFont("Helvetica", "", 10)
	pdf.SetTextColor(90, 90, 90)
	pdf.Cell(0, 6, "Slip Gaji Karyawan")
	pdf.Ln(10)

	pdf.SetTextColor(0, 0, 0)
	pdf.SetFont("Helvetica", "B", 11)
	slipNo := "-"
	if it.SlipNo != nil && strings.TrimSpace(*it.SlipNo) != "" {
		slipNo = *it.SlipNo
	}
	pdf.Cell(0, 6, fitText(pdf, "No. Slip: "+slipNo, 174))
	pdf.Ln(6)
	pdf.SetFont("Helvetica", "", 10)
	runType := "Bulanan"
	if it.RunType == "thr" {
		runType = "THR"
	} else if it.RunType == "extra" {
		runType = "Slip tambahan"
	}
	rows := [][2]string{
		{"Periode", it.Period + " (" + runType + ")"},
		{"Nama", it.EmployeeName},
		{"Jabatan", it.PositionName},
		{"Departemen", it.DepartmentName},
		{"Status PTKP", strings.TrimSpace(it.PTKPStatus + " (TER " + it.TERCategory + ")")},
	}
	for _, r := range rows {
		pdf.CellFormat(40, 6, r[0], "", 0, "", false, 0, "")
		pdf.CellFormat(0, 6, fitText(pdf, ": "+r[1], 130), "", 1, "", false, 0, "")
	}
	pdf.Ln(4)

	// Dua kolom berdampingan: pendapatan (76+32) di kiri, potongan (40+20) di kanan; total 174 mm.
	const (
		earnNameW  = 76.0
		earnValW   = 32.0
		gapW       = 6.0
		dedNameW   = 40.0
		dedValW    = 20.0
		namePad    = 3.0
		valPad     = 2.0
		tableRowH  = 6.0
		totalRowH  = 8.0
		payLabelW  = 70.0
		footerText = "Slip gaji ini dibuat otomatis oleh Eraya HR. PPh 21 dihitung dengan tarif efektif rata-rata (PP 58/2023) untuk masa Januari-November dan tarif Pasal 17 UU PPh untuk masa Desember."
	)
	pdf.SetFont("Helvetica", "B", 10)
	pdf.SetFillColor(235, 238, 245)
	pdf.CellFormat(earnNameW+earnValW, 7, "Pendapatan", "1", 0, "L", true, 0, "")
	pdf.CellFormat(gapW, 7, "", "0", 0, "L", false, 0, "")
	pdf.CellFormat(dedNameW+dedValW, 7, "Potongan", "1", 1, "L", true, 0, "")

	type line struct{ name, val string }
	var earns, deds []line
	var bpjsCompany int64
	for _, b := range it.Breakdown {
		if b.Kind == "bpjs_company" {
			bpjsCompany += b.Amount
			continue
		}
		label := b.Name
		if b.Note != "" {
			label += " (" + b.Note + ")"
		}
		l := line{label, money.Format(b.Amount)}
		switch b.Kind {
		case "earning", "overtime", "reimbursement":
			earns = append(earns, l)
		default:
			deds = append(deds, l)
		}
	}
	deds = append(deds, line{payslipPPhLabel(it), money.Format(it.PPh21)})
	n := len(earns)
	if len(deds) > n {
		n = len(deds)
	}
	pdf.SetFont("Helvetica", "", 9)
	for i := 0; i < n; i++ {
		if i < len(earns) {
			pdf.CellFormat(earnNameW, tableRowH, fitText(pdf, earns[i].name, earnNameW-namePad), "1", 0, "L", false, 0, "")
			pdf.CellFormat(earnValW, tableRowH, fitText(pdf, earns[i].val, earnValW-valPad), "1", 0, "R", false, 0, "")
		} else {
			pdf.CellFormat(earnNameW+earnValW, tableRowH, "", "1", 0, "L", false, 0, "")
		}
		pdf.CellFormat(gapW, tableRowH, "", "0", 0, "L", false, 0, "")
		if i < len(deds) {
			pdf.CellFormat(dedNameW, tableRowH, fitText(pdf, deds[i].name, dedNameW-namePad), "1", 0, "L", false, 0, "")
			pdf.CellFormat(dedValW, tableRowH, fitText(pdf, deds[i].val, dedValW-valPad), "1", 1, "R", false, 0, "")
		} else {
			pdf.CellFormat(dedNameW+dedValW, tableRowH, "", "1", 1, "L", false, 0, "")
		}
	}
	pdf.Ln(4)
	pdf.SetFont("Helvetica", "B", 10)
	pdf.CellFormat(earnNameW, totalRowH, "Total Pendapatan", "1", 0, "L", false, 0, "")
	pdf.CellFormat(earnValW, totalRowH, fitText(pdf, money.Format(it.EarningsTotal), earnValW-valPad), "1", 0, "R", false, 0, "")
	pdf.CellFormat(gapW, totalRowH, "", "0", 0, "L", false, 0, "")
	pdf.CellFormat(dedNameW, totalRowH, "Total Potongan", "1", 0, "L", false, 0, "")
	pdf.CellFormat(dedValW, totalRowH, fitText(pdf, money.Format(payslipTotalDeductions(it)), dedValW-valPad), "1", 1, "R", false, 0, "")
	pdf.Ln(2)
	pdf.SetFont("Helvetica", "B", 13)
	pdf.CellFormat(payLabelW, 10, "Take Home Pay", "1", 0, "L", true, 0, "")
	pdf.CellFormat(174-payLabelW, 10, money.Format(it.NetPay), "1", 1, "R", true, 0, "")
	if bpjsCompany > 0 {
		pdf.Ln(2)
		pdf.SetFont("Helvetica", "", 9)
		pdf.CellFormat(0, 6, "Iuran BPJS ditanggung perusahaan (tidak memotong gaji): "+money.Format(bpjsCompany), "", 1, "L", false, 0, "")
	}
	pdf.Ln(8)
	pdf.SetFont("Helvetica", "", 8)
	pdf.SetTextColor(110, 110, 110)
	pdf.MultiCell(0, 4, footerText, "", "L", false)

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
