// Package brand: whitelabel, satu merek untuk seluruh instalasi (tabel direktori app_brand, satu baris). Konsep dan bentuk
// datanya sama dengan IAS, karena merek yang disimpan di sini juga dikirim ke sana (integration/ias/brand.go).
package brand

import (
	"bytes"
	"context"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"log/slog"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"eraya-hr/backend/internal/platform/validate"
)

// DefaultName dipakai di teks yang tidak bisa tanpa nama (email, aplikasi autentikator) saat nama aplikasi dikosongkan.
const DefaultName = "HR"

// Text: isian yang sama bentuknya saat dibaca, disimpan, dan dikirim ke IAS. Kosong = tampilan bawaan.
type Text struct {
	Name       string `json:"name"`  // boleh dua baris; "" = tidak ditampilkan
	Color      string `json:"color"` // #rrggbb
	Headline   string `json:"headline"`
	Tagline    string `json:"tagline"`
	LoginStyle string `json:"login_style"` // "" = umum | hospital; hanya dipakai HR, IAS mengabaikannya
	HideSSO    bool   `json:"hide_sso"`
	HideDocs   bool   `json:"hide_docs"`
	WhatsApp   string `json:"whatsapp"` // angka saja, diawali kode negara
	Email      string `json:"email"`
	TermsURL   string `json:"terms_url"`
	PrivacyURL string `json:"privacy_url"`
}

// Brand: gambar berupa alamat, "" = bawaan.
type Brand struct {
	Text
	Logo    string `json:"logo"`
	Favicon string `json:"favicon"`
	LoginBG string `json:"login_bg"`
}

// Input: gambar base64 (logo dan favicon PNG, login_bg JPEG); null = tidak diubah, "" = hapus.
type Input struct {
	Text
	Logo    *[]byte `json:"logo"`
	Favicon *[]byte `json:"favicon"`
	LoginBG *[]byte `json:"login_bg"`
}

var (
	colorRe  = regexp.MustCompile(`^(#[0-9a-f]{6})?$`)
	nonDigit = regexp.MustCompile(`\D`)
)

// Normalize merapikan isian dan memeriksanya. Aturannya sama dengan IAS supaya yang tersimpan di sini tidak ditolak di sana.
func (in *Input) Normalize() validate.Errors {
	e := validate.Errors{}
	var lines []string
	for l := range strings.SplitSeq(in.Name, "\n") {
		if l = strings.Join(strings.Fields(l), " "); l != "" {
			lines = append(lines, l)
		}
	}
	in.Name = strings.Join(lines, "\n")
	validate.MaxLen(e, "name", in.Name, 40)
	if len(lines) > 2 || strings.ContainsFunc(strings.Join(lines, ""), unicode.IsControl) {
		e.Add("name", "maksimal dua baris teks")
	}
	for _, f := range []struct {
		key string
		s   *string
		max int
	}{{"headline", &in.Headline, 100}, {"tagline", &in.Tagline, 300}, {"email", &in.Email, 254}, {"terms_url", &in.TermsURL, 300}, {"privacy_url", &in.PrivacyURL, 300}} {
		*f.s = strings.Join(strings.Fields(*f.s), " ")
		validate.MaxLen(e, f.key, *f.s, f.max)
		if strings.ContainsFunc(*f.s, unicode.IsControl) {
			e.Add(f.key, "berisi karakter yang tidak didukung")
		}
	}
	if in.Color = strings.ToLower(strings.TrimSpace(in.Color)); !colorRe.MatchString(in.Color) {
		e.Add("color", "warna berbentuk #rrggbb")
	}
	if in.LoginStyle != "" && in.LoginStyle != "hospital" {
		e.Add("login_style", "gaya tidak dikenal")
	}
	if in.WhatsApp = nonDigit.ReplaceAllString(in.WhatsApp, ""); strings.HasPrefix(in.WhatsApp, "0") {
		in.WhatsApp = "62" + in.WhatsApp[1:]
	}
	if n := len(in.WhatsApp); n > 0 && (n < 8 || n > 15) {
		e.Add("whatsapp", "nomor tidak valid")
	}
	if in.Email != "" && !validate.Email(in.Email) {
		e.Add("email", "email tidak valid")
	}
	for k, s := range map[string]string{"terms_url": in.TermsURL, "privacy_url": in.PrivacyURL} { // dipasang sebagai href: javascript: ditolak
		if s == "" {
			continue
		}
		if u, err := url.Parse(s); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			e.Add(k, "alamat harus diawali https:// atau http://")
		}
	}
	for _, f := range []struct {
		key         string
		img         *[]byte
		format      string
		px, maxSize int
	}{{"logo", in.Logo, "png", 600, 600 << 10}, {"favicon", in.Favicon, "png", 600, 600 << 10}, {"login_bg", in.LoginBG, "jpeg", 1920, 1 << 20}} {
		if f.img != nil && len(*f.img) > 0 && !validImage(*f.img, f.format, f.px, f.maxSize) {
			e.Add(f.key, "gambar tidak valid atau terlalu besar")
		}
	}
	return e
}

func validImage(b []byte, format string, maxPx, maxBytes int) bool {
	if len(b) > maxBytes {
		return false
	}
	// Ukuran dibaca dari header dulu: gambar raksasa ditolak sebelum didekode.
	c, f, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || f != format || c.Width > maxPx || c.Height > maxPx {
		return false
	}
	_, _, err = image.Decode(bytes.NewReader(b))
	return err == nil
}

const textCols = `name, color, headline, tagline, login_style, hide_sso, hide_docs, whatsapp, email, terms_url, privacy_url`

func (t *Text) scan() []any {
	return []any{&t.Name, &t.Color, &t.Headline, &t.Tagline, &t.LoginStyle, &t.HideSSO, &t.HideDocs, &t.WhatsApp, &t.Email, &t.TermsURL, &t.PrivacyURL}
}

// DB: pool atau koneksi.
type DB interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func Get(ctx context.Context, db DB) (b Brand, err error) {
	var logo, favicon, bg bool
	var at time.Time
	if err = db.QueryRow(ctx, `SELECT `+textCols+`, logo IS NOT NULL, favicon IS NOT NULL, login_bg IS NOT NULL, updated_at FROM app_brand`).
		Scan(append(b.scan(), &logo, &favicon, &bg, &at)...); err != nil {
		return
	}
	// ?v= berganti tiap kali disimpan, jadi gambarnya boleh disimpan peramban selamanya.
	for _, x := range []struct {
		has  bool
		dst  *string
		kind string
	}{{logo, &b.Logo, "logo"}, {favicon, &b.Favicon, "favicon"}, {bg, &b.LoginBG, "login-bg"}} {
		if x.has {
			*x.dst = fmt.Sprintf("/api/v1/brand/%s?v=%d", x.kind, at.UnixMilli())
		}
	}
	return
}

// Image: kind = logo | favicon | login-bg; nil = memakai bawaan.
func Image(ctx context.Context, db DB, kind string) (img []byte, err error) {
	err = db.QueryRow(ctx, `SELECT CASE $1 WHEN 'logo' THEN logo WHEN 'favicon' THEN favicon WHEN 'login-bg' THEN login_bg END FROM app_brand`, kind).Scan(&img)
	return
}

// Save menyimpan merek yang sudah lolos Normalize dan menandainya untuk dikirim ke IAS.
func Save(ctx context.Context, tx pgx.Tx, in Input) error {
	img := func(p *[]byte) []byte { // kosong = NULL (hapus)
		if p == nil || len(*p) == 0 {
			return nil
		}
		return *p
	}
	_, err := tx.Exec(ctx, `UPDATE app_brand SET (`+textCols+`) = ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11),
		logo = CASE WHEN $12 THEN $13::bytea ELSE logo END, favicon = CASE WHEN $14 THEN $15::bytea ELSE favicon END,
		login_bg = CASE WHEN $16 THEN $17::bytea ELSE login_bg END,
		updated_at = clock_timestamp(), ias_sync_pending = true, ias_sync_error = NULL`,
		in.Name, in.Color, in.Headline, in.Tagline, in.LoginStyle, in.HideSSO, in.HideDocs, in.WhatsApp, in.Email, in.TermsURL, in.PrivacyURL,
		in.Logo != nil, img(in.Logo), in.Favicon != nil, img(in.Favicon), in.LoginBG != nil, img(in.LoginBG))
	return err
}

// Pending: merek lengkap yang belum sampai ke IAS (gambar yang tidak ada = "", supaya di IAS ikut terhapus); ok false = tidak ada.
func Pending(ctx context.Context, db DB) (in Input, at time.Time, ok bool, err error) {
	var logo, favicon, bg []byte
	err = db.QueryRow(ctx, `SELECT `+textCols+`, COALESCE(logo, ''), COALESCE(favicon, ''), COALESCE(login_bg, ''), updated_at, ias_sync_pending FROM app_brand`).
		Scan(append(in.scan(), &logo, &favicon, &bg, &at, &ok)...)
	in.Logo, in.Favicon, in.LoginBG = &logo, &favicon, &bg
	return
}

// Name: nama aplikasi untuk email dan MFA. Tidak pernah gagal: email tetap harus terkirim walau merek tidak terbaca.
func Name(ctx context.Context, pool *pgxpool.Pool) string {
	var n string
	if err := pool.QueryRow(ctx, `SELECT name FROM app_brand`).Scan(&n); err != nil {
		slog.Error("brand name", "err", err)
	}
	if n == "" {
		return DefaultName
	}
	return strings.ReplaceAll(n, "\n", " ") // masuk ke subjek email: tidak boleh ada baris baru
}
