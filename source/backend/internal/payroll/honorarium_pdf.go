package payroll

import (
	"bytes"
	"context"
	"time"

	"github.com/go-pdf/fpdf"
	"github.com/google/uuid"

	"eraya-hr/backend/internal/platform/money"
)

// HonorariumPDF: bukti pemotongan PPh 21 bukan pegawai satu pembayaran (memakai kop & penanda tangan tata letak slip).
func (s *Service) HonorariumPDF(ctx context.Context, companyID, id uuid.UUID) ([]byte, string, error) {
	h, err := s.getHonorarium(ctx, companyID, id)
	if err != nil {
		return nil, "", err
	}
	name, npwp := s.companyInfo(ctx, companyID)
	layout, err := s.GetPayslipLayout(ctx, companyID)
	if err != nil {
		return nil, "", err
	}
	data, err := renderHonorariumPDF(name, npwp, layout, h)
	return data, safeFilename("bukti-potong-"+h.BPNo+"-"+h.PayeeName) + ".pdf", err
}

func renderHonorariumPDF(companyName, companyNPWP string, layout PayslipLayout, h Honorarium) ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(18, 18, 18)
	pdf.SetTitle("Bukti Potong PPh 21 "+h.BPNo, true)
	pdf.SetCreator("Eraya HR", true)
	pdf.AddPage()
	x := 18.0
	if layout.Logo != "" {
		if w, ok := pdfImage(pdf, "logo", layout.Logo, 18, 18, 14); ok {
			x = 18 + w + 4
		}
	}
	textW := 174 - (x - 18)
	pdf.SetXY(x, 18)
	pdf.SetFont("Helvetica", "B", 14)
	pdf.Cell(textW, 7, fitText(pdf, companyName, textW))
	pdf.Ln(7)
	pdf.SetX(x)
	pdf.SetFont("Helvetica", "", 9)
	pdf.SetTextColor(80, 80, 80)
	pdf.Cell(textW, 5, fitText(pdf, "NPWP Pemotong: "+orDash(companyNPWP), textW))
	pdf.SetTextColor(0, 0, 0)
	pdf.SetY(38)
	pdf.SetFont("Helvetica", "B", 11)
	pdf.Cell(0, 6, "Bukti Pemotongan PPh Pasal 21 Bukan Pegawai (Tidak Final)")
	pdf.Ln(6)
	pdf.SetFont("Helvetica", "", 10)
	masa := h.PaymentDate[5:7] + "-" + h.PaymentDate[:4]
	pdf.Cell(0, 5, pdfText("Nomor: "+h.BPNo+"    Masa Pajak: "+masa+"    Tanggal: "+h.PaymentDate))
	pdf.Ln(9)

	const labelW = 80.0
	row := func(label, value string) {
		pdf.SetFont("Helvetica", "", 10)
		pdf.CellFormat(labelW, 6.5, fitText(pdf, label, labelW-3), "1", 0, "L", false, 0, "")
		pdf.CellFormat(174-labelW, 6.5, fitText(pdf, value, 174-labelW-3), "1", 1, "L", false, 0, "")
	}
	section := func(title string) {
		pdf.SetFont("Helvetica", "B", 10)
		pdf.SetFillColor(235, 238, 245)
		pdf.CellFormat(174, 7, title, "1", 1, "L", true, 0, "")
	}
	section("A. Identitas Penerima Penghasilan")
	row("Nama", h.PayeeName)
	row("NIK", h.PayeeNIK)
	row("NPWP", orDash(h.PayeeNPWP))
	pdf.Ln(4)
	section("B. Penghasilan dan PPh Pasal 21 yang Dipotong")
	row("Jenis penghasilan", "Honorarium / imbalan bukan pegawai")
	row("Keterangan", h.Description)
	row("Penghasilan bruto", money.Format(h.Gross))
	row("Dasar pengenaan pajak (50% x bruto)", money.Format(h.DPP))
	row("Tarif", "Pasal 17 UU PPh (kumulatif dalam tahun pajak)")
	row("PPh Pasal 21 dipotong", money.Format(h.PPh21))
	row("Jumlah dibayarkan", money.Format(h.Net))
	pdf.Ln(8)

	pdf.SetFont("Helvetica", "", 10)
	pdf.SetX(122)
	pdf.Cell(70, 5, fitText(pdf, orDefault(layout.SignerTitle, "Pemotong PPh 21,"), 70))
	pdf.Ln(6)
	y := pdf.GetY()
	if layout.Signature != "" {
		pdfImage(pdf, "signature", layout.Signature, 122, y, 18)
	}
	pdf.SetXY(122, y+20)
	pdf.SetFont("Helvetica", "B", 10)
	pdf.Cell(70, 5, fitText(pdf, orDefault(layout.SignerName, companyName), 70))
	pdf.Ln(12)
	pdf.SetFont("Helvetica", "", 8)
	pdf.SetTextColor(110, 110, 110)
	pdf.MultiCell(0, 4, "Dokumen ini dibuat otomatis oleh Eraya HR pada "+time.Now().In(time.FixedZone("WIB", 7*3600)).Format("02-01-2006")+
		". Bukti potong resmi diterbitkan melalui aplikasi DJP (Coretax); pastikan angka sama sebelum dilaporkan.", "", "L", false)
	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
