package payroll

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"

	"eraya-hr/backend/internal/platform/money"
)

var reportColumnLabels = map[string]string{
	"periode":               "Periode",
	"jenis":                 "Jenis",
	"run_no":                "No. Run",
	"ias_status":            "Status IAS",
	"karyawan":              "Karyawan",
	"bruto":                 "Bruto",
	"potongan":              "Potongan",
	"pph21":                 "PPh 21",
	"bersih":                "Bersih",
	"departemen":            "Departemen",
	"nama":                  "Nama",
	"npwp":                  "NPWP",
	"pemotong":              "Pemotong",
	"npwp_pemotong":         "NPWP Pemotong",
	"ptkp":                  "PTKP",
	"pengajuan":             "Pengajuan",
	"jam":                   "Jam",
	"upah":                  "Upah",
	"kasbon":                "Kasbon",
	"cicilan_bulanan":       "Cicilan/bulan",
	"sudah_dibayar":         "Sudah dibayar",
	"sisa":                  "Sisa",
	"status":                "Status",
	"catatan":               "Catatan",
	"bpjs_perusahaan":       "BPJS perusahaan",
	"kes_karyawan":          "Kes karyawan",
	"kes_perusahaan":        "Kes perusahaan",
	"kes_keluarga_tambahan": "Kes keluarga",
	"jht_karyawan":          "JHT karyawan",
	"jht_perusahaan":        "JHT perusahaan",
	"jkk":                   "JKK",
	"jkm":                   "JKM",
	"jp_karyawan":           "JP karyawan",
	"jp_perusahaan":         "JP perusahaan",
	"total_karyawan":        "Total karyawan",
	"total_perusahaan":      "Total perusahaan",
	"peserta_jkp":           "Peserta JKP",
	"menunggu":              "Menunggu",
	"disetujui":             "Disetujui",
	"ditolak":               "Ditolak",
	"dibayar":               "Dibayar",
	"total_disetujui":       "Total disetujui",
	"total_dibayar":         "Total dibayar",
	"belum_dibayar":         "Belum dibayar",
}

func reportColumnLabel(key string) string {
	if v, ok := reportColumnLabels[key]; ok {
		return v
	}
	k := strings.ReplaceAll(key, "_", " ")
	if k == "" {
		return k
	}
	return strings.ToUpper(k[:1]) + k[1:]
}

// reportPDFBytes membuat lembar laporan payroll A4 mendatar (kop perusahaan, tabel, nomor halaman).
// Kolom pada moneyCols ditulis sebagai rupiah (nilai string int64 dari baris laporan).
func reportPDFBytes(company, title, year string, header []string, rows [][]string, moneyCols []int) ([]byte, error) {
	pdf := fpdf.New("L", "mm", "A4", "")
	pdf.SetMargins(10, 10, 10)
	pdf.SetTitle(title, true)
	pdf.SetCreator("Eraya HR", true)
	pdf.SetAutoPageBreak(false, 10)
	pdf.AliasNbPages("{nb}")
	pdf.SetFooterFunc(func() {
		pdf.SetY(-9)
		pdf.SetFont("Helvetica", "", 8)
		pdf.SetTextColor(110, 110, 110)
		pdf.CellFormat(0, 4, fmt.Sprintf("Halaman %d dari {nb}", pdf.PageNo()), "", 0, "R", false, 0, "")
		pdf.SetTextColor(0, 0, 0)
	})

	const pageW, pageH = 297.0, 210.0
	const usable = pageW - 20.0
	const rowH = 6.0

	moneySet := map[int]bool{}
	for _, c := range moneyCols {
		moneySet[c] = true
	}
	disp := make([][]string, len(rows))
	for i, row := range rows {
		disp[i] = make([]string, len(header))
		for j := range header {
			if j >= len(row) {
				continue
			}
			v := row[j]
			if moneySet[j] {
				if n, err := strconv.ParseInt(v, 10, 64); err == nil {
					v = money.Format(n)
				}
			}
			disp[i][j] = v
		}
	}
	labels := make([]string, len(header))
	for i, h := range header {
		labels[i] = reportColumnLabel(h)
	}

	// Lebar kolom mengikuti isi terpanjang (maks 70 mm), lalu diskala agar pas lebar halaman.
	widths := make([]float64, len(header))
	pdf.SetFont("Helvetica", "B", 8)
	for i, l := range labels {
		w := pdf.GetStringWidth(pdfText(l)) + 4
		if w < 16 {
			w = 16
		}
		if w > 70 {
			w = 70
		}
		widths[i] = w
	}
	pdf.SetFont("Helvetica", "", 8)
	for _, row := range disp {
		for i, v := range row {
			if w := pdf.GetStringWidth(pdfText(v)) + 4; w > widths[i] {
				if w > 70 {
					w = 70
				}
				widths[i] = w
			}
		}
	}
	var total float64
	for _, w := range widths {
		total += w
	}
	if total > 0 {
		for i := range widths {
			widths[i] = widths[i] * usable / total
		}
	}

	drawTitle := func() {
		pdf.SetTextColor(0, 0, 0)
		if strings.TrimSpace(company) == "" {
			company = "Eraya HR"
		}
		pdf.SetFont("Helvetica", "B", 13)
		pdf.CellFormat(0, 7, fitText(pdf, company, usable), "", 1, "L", false, 0, "")
		pdf.SetFont("Helvetica", "B", 11)
		heading := title
		if strings.TrimSpace(year) != "" {
			heading += " - Tahun " + year
		}
		pdf.CellFormat(0, 6, fitText(pdf, heading, usable), "", 1, "L", false, 0, "")
		pdf.SetFont("Helvetica", "", 8)
		pdf.SetTextColor(110, 110, 110)
		printed := "Dicetak " + time.Now().In(time.FixedZone("WIB", 7*3600)).Format("02-01-2006 15:04") + " WIB oleh Eraya HR"
		pdf.CellFormat(0, 4, printed, "", 1, "L", false, 0, "")
		pdf.Ln(2)
	}

	drawHead := func() {
		pdf.SetFont("Helvetica", "B", 8)
		pdf.SetTextColor(0, 0, 0)
		pdf.SetFillColor(235, 238, 245)
		for i, l := range labels {
			pdf.CellFormat(widths[i], 7, fitText(pdf, l, widths[i]-3), "1", 0, "C", true, 0, "")
		}
		pdf.Ln(7)
	}

	pdf.AddPage()
	drawTitle()
	if len(disp) == 0 {
		drawHead()
		pdf.SetFont("Helvetica", "", 9)
		pdf.CellFormat(usable, 8, "Tidak ada data.", "1", 0, "C", false, 0, "")
		pdf.Ln(8)
	} else {
		headerDrawn := false
		for _, row := range disp {
			if headerDrawn && pdf.GetY()+rowH > pageH-20 {
				pdf.AddPage()
				drawTitle()
				headerDrawn = false
			}
			if !headerDrawn {
				drawHead()
				headerDrawn = true
			}
			pdf.SetFont("Helvetica", "", 8)
			for i, v := range row {
				align := "L"
				if moneySet[i] {
					align = "R"
				}
				pdf.CellFormat(widths[i], rowH, fitText(pdf, v, widths[i]-3), "1", 0, align, false, 0, "")
			}
			pdf.Ln(rowH)
		}
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
