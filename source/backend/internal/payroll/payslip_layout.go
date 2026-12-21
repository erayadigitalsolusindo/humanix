package payroll

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"strings"

	"github.com/go-pdf/fpdf"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/db"
)

// PayslipLayout: kop, kaki, dan penanda tangan slip gaji PDF per perusahaan (HR-PR-08).
// Logo & Signature berupa data URL PNG/JPEG (maks ±300 KB).
type PayslipLayout struct {
	Logo        string `json:"logo"`
	HeaderText  string `json:"header_text"`
	FooterText  string `json:"footer_text"`
	SignerName  string `json:"signer_name"`
	SignerTitle string `json:"signer_title"`
	Signature   string `json:"signature"`
}

const maxLayoutImage = 400_000

func (s *Service) GetPayslipLayout(ctx context.Context, companyID uuid.UUID) (PayslipLayout, error) {
	var l PayslipLayout
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT COALESCE(logo,''), header_text, footer_text, signer_name, signer_title, COALESCE(signature,'')
			FROM payslip_settings WHERE company_id=$1`, companyID).Scan(&l.Logo, &l.HeaderText, &l.FooterText, &l.SignerName, &l.SignerTitle, &l.Signature)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	})
	return l, err
}

func validImage(e map[string]string, field, v string) {
	if v == "" {
		return
	}
	if _, _, err := decodeImage(v); err != nil {
		e[field] = "harus gambar PNG/JPEG (data URL)"
	} else if len(v) > maxLayoutImage {
		e[field] = "ukuran gambar maks 300 KB"
	}
}

func (s *Service) SetPayslipLayout(ctx context.Context, companyID, accountID uuid.UUID, in PayslipLayout) (PayslipLayout, error) {
	in.HeaderText, in.FooterText = strings.TrimSpace(in.HeaderText), strings.TrimSpace(in.FooterText)
	in.SignerName, in.SignerTitle = strings.TrimSpace(in.SignerName), strings.TrimSpace(in.SignerTitle)
	e := map[string]string{}
	validImage(e, "logo", in.Logo)
	validImage(e, "signature", in.Signature)
	for f, v := range map[string]struct {
		s   string
		max int
	}{"header_text": {in.HeaderText, 300}, "footer_text": {in.FooterText, 500}, "signer_name": {in.SignerName, 100}, "signer_title": {in.SignerTitle, 100}} {
		if len([]rune(v.s)) > v.max {
			e[f] = "terlalu panjang"
		}
	}
	if len(e) > 0 {
		return PayslipLayout{}, inputErr(e)
	}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO payslip_settings (company_id, logo, header_text, footer_text, signer_name, signer_title, signature)
			VALUES ($1,NULLIF($2,''),$3,$4,$5,$6,NULLIF($7,''))
			ON CONFLICT (company_id) DO UPDATE SET logo=EXCLUDED.logo, header_text=EXCLUDED.header_text, footer_text=EXCLUDED.footer_text,
				signer_name=EXCLUDED.signer_name, signer_title=EXCLUDED.signer_title, signature=EXCLUDED.signature, updated_at=now()`,
			companyID, in.Logo, in.HeaderText, in.FooterText, in.SignerName, in.SignerTitle, in.Signature); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "payroll.payslip_layout.set", "company", companyID.String(),
			map[string]any{"logo": in.Logo != "", "signature": in.Signature != "", "signer_name": in.SignerName})
	})
	return in, err
}

// decodeImage membaca data URL PNG/JPEG menjadi byte + tipe gambar fpdf.
func decodeImage(dataURL string) ([]byte, string, error) {
	var typ string
	switch {
	case strings.HasPrefix(dataURL, "data:image/png;base64,"):
		typ = "PNG"
	case strings.HasPrefix(dataURL, "data:image/jpeg;base64,"), strings.HasPrefix(dataURL, "data:image/jpg;base64,"):
		typ = "JPG"
	default:
		return nil, "", errors.New("format gambar tidak didukung")
	}
	raw, err := base64.StdEncoding.DecodeString(dataURL[strings.Index(dataURL, ",")+1:])
	if err != nil || len(raw) == 0 {
		return nil, "", errors.New("base64 tidak valid")
	}
	return raw, typ, nil
}

// pdfImage mendaftarkan gambar data URL ke PDF; tinggi h mm, lebar mengikuti rasio. Gagal = (0, false), slip tetap dibuat.
func pdfImage(pdf *fpdf.Fpdf, name, dataURL string, x, y, h float64) (float64, bool) {
	raw, typ, err := decodeImage(dataURL)
	if err != nil {
		return 0, false
	}
	opt := fpdf.ImageOptions{ImageType: typ}
	info := pdf.RegisterImageOptionsReader(name, opt, bytes.NewReader(raw))
	if pdf.Ok() == false || info == nil || info.Height() == 0 {
		pdf.ClearError()
		return 0, false
	}
	w := info.Width() * h / info.Height()
	pdf.ImageOptions(name, x, y, w, h, false, opt, 0, "")
	return w, true
}
