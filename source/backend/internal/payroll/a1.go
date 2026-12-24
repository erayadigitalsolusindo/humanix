package payroll

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/money"
)

// ErrA1NotIssued: bukti potong belum bernomor (harus diterbitkan dulu sebelum cetak PDF).
var ErrA1NotIssued = errors.New("nomor bukti potong A1 belum diterbitkan")

// A1Slip adalah ringkasan bukti potong PPh 21 setahun (1721-A1) satu karyawan.
type A1Slip struct {
	EmployeeID   uuid.UUID `json:"employee_id"`
	EmployeeName string    `json:"employee_name"`
	NIK          string    `json:"nik,omitempty"`
	NPWP         string    `json:"npwp,omitempty"`
	PTKPStatus   string    `json:"ptkp_status"`
	Number       string    `json:"number"`
	Months       int       `json:"months"`
	Gross        int64     `json:"gross"`
	BPJSPremium  int64     `json:"bpjs_premium"` // premi JKK/JKM/BPJS Kesehatan dibayar pemberi kerja (sudah termasuk Gross)
	BiayaJabatan int64     `json:"biaya_jabatan"`
	Pension      int64     `json:"pension"` // iuran JHT + JP dibayar karyawan
	Net          int64     `json:"net"`
	PKP          int64     `json:"pkp"`
	PPhTerutang  int64     `json:"pph_terutang"`
	PPhWithheld  int64     `json:"pph_withheld"` // termasuk PPh 21 DTP
	PPhDTP       int64     `json:"pph_dtp"`      // PPh 21 ditanggung pemerintah`
	NetPay       int64     `json:"net_pay"`
	// HR-PR-19: pemotong PPh 21 (cabang karyawan → default → perusahaan).
	WithholderName string `json:"withholder_name"`
	WithholderNPWP string `json:"withholder_npwp"`
}

func a1FromTotals(employeeID uuid.UUID, name, nik, npwp, ptkp string, months int, gross, premium, pension, withheld, netPay int64) A1Slip {
	ptkp = NormalizePTKP(ptkp)
	gross += premium
	biaya := gross * 5 / 100
	if biaya > 6_000_000 {
		biaya = 6_000_000
	}
	net := gross - biaya - pension
	if net < 0 {
		net = 0
	}
	pkp := net - PTKPAnnual(ptkp)
	if pkp < 0 {
		pkp = 0
	}
	pkp = (pkp / 1000) * 1000
	return A1Slip{
		EmployeeID: employeeID, EmployeeName: name, NIK: nik, NPWP: npwp, PTKPStatus: ptkp, Months: months,
		Gross: gross, BPJSPremium: premium, BiayaJabatan: biaya, Pension: pension, Net: net, PKP: pkp,
		PPhTerutang: Pasal17Annual(pkp), PPhWithheld: withheld, NetPay: netPay,
	}
}

// ensureA1Numbers memberi nomor A1/<tahun>/<urut> untuk karyawan yang punya payroll final di tahun itu.
func (s *Service) ensureA1Numbers(ctx context.Context, companyID, accountID uuid.UUID, year string) error {
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		// Karyawan dengan payroll final tahun ini.
		rows, err := tx.Query(ctx, `SELECT DISTINCT i.employee_id, e.name
			FROM payroll_items i JOIN payroll_runs r ON r.id=i.run_id JOIN employees e ON e.id=i.employee_id
			WHERE i.company_id=$1 AND r.status='finalized' AND i.tax_type='pph21' AND substr(r.period,1,4)=$2::text
			  AND NOT EXISTS (SELECT 1 FROM payroll_a1_slips s WHERE s.company_id=$1 AND s.tax_year=$2::int AND s.employee_id=i.employee_id)
			ORDER BY e.name`, companyID, year)
		if err != nil {
			return err
		}
		type emp struct {
			id   uuid.UUID
			name string
		}
		var todo []emp
		for rows.Next() {
			var e emp
			if err := rows.Scan(&e.id, &e.name); err != nil {
				rows.Close()
				return err
			}
			todo = append(todo, e)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if len(todo) == 0 {
			return nil
		}
		// Nomor terbesar, bukan jumlah baris: nomor karyawan yang dihapus tidak boleh membuat nomor berikutnya bentrok.
		var existing int
		if err := tx.QueryRow(ctx, `SELECT COALESCE(max(substring(number from '[0-9]+$')::int),0) FROM payroll_a1_slips WHERE company_id=$1 AND tax_year=$2::int`, companyID, year).Scan(&existing); err != nil {
			return err
		}
		issued := 0
		for i, e := range todo {
			number := fmt.Sprintf("A1/%s/%03d", year, existing+i+1)
			if _, err := tx.Exec(ctx, `INSERT INTO payroll_a1_slips (company_id, tax_year, employee_id, number, issued_by)
				VALUES ($1,$2::int,$3,$4,$5) ON CONFLICT (company_id, tax_year, employee_id) DO NOTHING`, companyID, year, e.id, number, accountID); err != nil {
				return err
			}
			issued++
		}
		return activity.Log(ctx, tx, companyID, &accountID, "payroll.a1.issue", "payroll_a1_slip", year, map[string]any{"issued": issued})
	})
}

// IssueA1 menerbitkan nomor A1/<tahun>/<urut> untuk karyawan yang belum punya, lalu mengembalikan daftar A1.
func (s *Service) IssueA1(ctx context.Context, companyID, accountID uuid.UUID, year string) ([]A1Slip, error) {
	if err := s.ensureA1Numbers(ctx, companyID, accountID, year); err != nil {
		return nil, err
	}
	return s.ListA1(ctx, companyID, year)
}

// ListA1 menghitung 1721-A1 setahun untuk semua karyawan (hanya baca; nomor kosong bila belum diterbitkan).
func (s *Service) ListA1(ctx context.Context, companyID uuid.UUID, year string) ([]A1Slip, error) {
	out := []A1Slip{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT i.employee_id, COALESCE(MAX(e.name), MAX(i.employee_name)), COALESCE(MAX(e.nik),''), COALESCE(MAX(e.npwp),''), COALESCE(MAX(i.ptkp_status),''),
				COALESCE(SUM(CASE WHEN r.run_type='monthly' THEN 1 ELSE 0 END),0),
				COALESCE(SUM(i.earnings_total - i.nontaxable_total),0), COALESCE(SUM(i.bpjs_premium),0), COALESCE(SUM(i.pension_deduction),0),
				COALESCE(SUM(i.pph21),0), COALESCE(SUM(i.net_pay),0), COALESCE(MAX(s.number),''), COALESCE(SUM(i.pph_dtp),0)
			FROM payroll_items i JOIN payroll_runs r ON r.id=i.run_id
			LEFT JOIN employees e ON e.id=i.employee_id
			LEFT JOIN payroll_a1_slips s ON s.company_id=i.company_id AND s.employee_id=i.employee_id AND s.tax_year=$2::int
			WHERE i.company_id=$1 AND i.employee_id IS NOT NULL AND r.status='finalized' AND i.tax_type='pph21' AND substr(r.period,1,4)=$2::text
			GROUP BY i.employee_id ORDER BY 2`, companyID, year)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var slip A1Slip
			var name, nik, npwp, ptkp, number string
			var gross, premium, pension, withheld, netPay, dtp int64
			var months int
			var empID uuid.UUID
			if err := rows.Scan(&empID, &name, &nik, &npwp, &ptkp, &months, &gross, &premium, &pension, &withheld, &netPay, &number, &dtp); err != nil {
				return err
			}
			slip = a1FromTotals(empID, name, nik, npwp, ptkp, months, gross, premium, pension, withheld, netPay)
			slip.Number = number
			slip.PPhDTP = dtp
			out = append(out, slip)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		rows.Close()
		return attachWithholders(ctx, tx, companyID, out)
	})
	return out, err
}

func (s *Service) companyInfo(ctx context.Context, companyID uuid.UUID) (name, npwp string) {
	_ = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT name, COALESCE(npwp,'') FROM companies WHERE id=$1`, companyID).Scan(&name, &npwp)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	})
	return name, npwp
}

// A1PDF membuat PDF bukti potong 1721-A1 satu karyawan untuk tahun pajak tertentu.
func (s *Service) A1PDF(ctx context.Context, companyID uuid.UUID, year string, employeeID uuid.UUID) ([]byte, string, error) {
	list, err := s.ListA1(ctx, companyID, year)
	if err != nil {
		return nil, "", err
	}
	var found *A1Slip
	for i := range list {
		if list[i].EmployeeID == employeeID {
			found = &list[i]
			break
		}
	}
	if found == nil {
		return nil, "", ErrNotFound
	}
	if strings.TrimSpace(found.Number) == "" {
		return nil, "", ErrA1NotIssued
	}
	data, err := renderA1PDF(found.WithholderName, found.WithholderNPWP, year, *found)
	if err != nil {
		return nil, "", err
	}
	return data, safeFilename("1721-A1-"+year+"-"+found.EmployeeName) + ".pdf", nil
}

func renderA1PDF(companyName, companyNPWP, year string, s A1Slip) ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(18, 18, 18)
	pdf.SetTitle("Bukti Potong 1721-A1 "+year+" "+s.EmployeeName, true)
	pdf.SetCreator("Eraya HR", true)
	pdf.AddPage()
	pdf.SetFont("Helvetica", "B", 14)
	pdf.Cell(0, 8, fitText(pdf, companyName, 174))
	pdf.Ln(6)
	pdf.SetFont("Helvetica", "", 9)
	pdf.SetTextColor(80, 80, 80)
	pdf.Cell(0, 5, fitText(pdf, "NPWP Pemotong: "+orDash(companyNPWP), 174))
	pdf.SetTextColor(0, 0, 0)
	pdf.Ln(8)
	pdf.SetFont("Helvetica", "B", 11)
	pdf.Cell(0, 6, "Bukti Potong PPh Pasal 21 Tahunan (Formulir 1721-A1)")
	pdf.Ln(6)
	pdf.SetFont("Helvetica", "", 10)
	pdf.Cell(0, 5, "Nomor: "+pdfText(s.Number)+"    Tahun Pajak: "+year)
	pdf.Ln(10)

	const labelW = 80.0
	row := func(label, value string) {
		pdf.SetFont("Helvetica", "", 10)
		pdf.CellFormat(labelW, 6.5, fitText(pdf, label, labelW-3), "1", 0, "L", false, 0, "")
		pdf.CellFormat(174-labelW, 6.5, fitText(pdf, value, 174-labelW-3), "1", 1, "L", false, 0, "")
	}
	pdf.SetFont("Helvetica", "B", 10)
	pdf.SetFillColor(235, 238, 245)
	pdf.CellFormat(174, 7, "A. Identitas Penerima Penghasilan", "1", 1, "L", true, 0, "")
	row("Nama", s.EmployeeName)
	row("NIK", orDash(s.NIK))
	row("NPWP", orDash(s.NPWP))
	row("Status PTKP", s.PTKPStatus)
	row("Jumlah bulan gaji", fmt.Sprintf("%d", s.Months))
	pdf.Ln(4)
	pdf.SetFont("Helvetica", "B", 10)
	pdf.CellFormat(174, 7, "B. Penghitungan PPh Pasal 21 Setahun", "1", 1, "L", true, 0, "")
	row("Premi asuransi dibayar pemberi kerja", money.Format(s.BPJSPremium))
	row("Penghasilan bruto setahun", money.Format(s.Gross))
	row("Biaya jabatan (5%, maks Rp 6.000.000)", money.Format(s.BiayaJabatan))
	row("Iuran pensiun / JHT dibayar karyawan", money.Format(s.Pension))
	row("Penghasilan neto setahun", money.Format(s.Net))
	row("Penghasilan tidak kena pajak (PTKP)", money.Format(PTKPAnnual(s.PTKPStatus)))
	row("Penghasilan kena pajak (dibulatkan ribuan)", money.Format(s.PKP))
	row("PPh Pasal 21 terutang setahun", money.Format(s.PPhTerutang))
	if s.PPhDTP > 0 {
		row("PPh Pasal 21 dipotong (sudah dipotong)", money.Format(s.PPhWithheld-s.PPhDTP))
		row("PPh Pasal 21 ditanggung pemerintah (DTP)", money.Format(s.PPhDTP))
	} else {
		row("PPh Pasal 21 dipotong (sudah dipotong)", money.Format(s.PPhWithheld))
	}
	row("Selisih PPh 21 ("+selisihLabel(s.PPhTerutang-s.PPhWithheld)+")", money.Format(s.PPhTerutang-s.PPhWithheld))
	pdf.Ln(4)
	pdf.SetFont("Helvetica", "B", 10)
	pdf.CellFormat(174, 7, "C. Jumlah penghasilan bersih dibayarkan", "1", 1, "L", true, 0, "")
	row("Penghasilan dibayarkan (take home pay)", money.Format(s.NetPay))
	pdf.Ln(10)
	// Blok tanda tangan pemotong di kanan bawah.
	pdf.SetFont("Helvetica", "", 10)
	pdf.SetX(120)
	pdf.Cell(72, 5, "Pemotong PPh 21,")
	pdf.Ln(16)
	pdf.SetX(120)
	pdf.SetFont("Helvetica", "B", 10)
	pdf.Cell(72, 5, fitText(pdf, companyName, 72))
	pdf.Ln(10)
	pdf.SetFont("Helvetica", "", 8)
	pdf.SetTextColor(110, 110, 110)
	pdf.MultiCell(0, 4, "Dokumen ini dibuat otomatis berdasarkan payroll final tahun pajak "+year+" pada "+time.Now().In(time.FixedZone("WIB", 7*3600)).Format("02-01-2006")+". Pastikan angka cocok dengan perhitungan pajak resmi sebelum dilaporkan ke DJP.", "", "L", false)
	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// selisihLabel: PPh terutang > dipotong = kurang potong; < = lebih potong.
func selisihLabel(diff int64) string {
	switch {
	case diff > 0:
		return "kurang potong"
	case diff < 0:
		return "lebih potong"
	default:
		return "pas"
	}
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}
