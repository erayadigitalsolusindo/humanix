package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // RFC 6238 TOTP memakai HMAC-SHA1 (kompatibel Google Authenticator dkk.)
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/skip2/go-qrcode"

	"eraya-hr/backend/internal/brand"
	"eraya-hr/backend/internal/platform/crypto"
)

// HR-ORG-02: verifikasi email akun lokal (tautan sekali pakai 24 jam) dan MFA TOTP (RFC 6238, 6 digit, 30 detik).

var (
	ErrMFARequired     = errors.New("kode MFA wajib")
	ErrMFAInvalid      = errors.New("kode MFA salah")
	ErrMFALocked       = errors.New("terlalu banyak percobaan kode MFA")
	ErrMFAState        = errors.New("status MFA tidak sesuai")
	ErrVerifyInvalid   = errors.New("tautan verifikasi tidak valid atau kedaluwarsa")
	ErrEmailUnverified = errors.New("email akun belum diverifikasi")
)

const (
	verifyTTL      = 24 * time.Hour
	totpStep       = 30
	totpMaxFails   = 5
	totpLockWindow = 15 * time.Minute
)

// SetWebBaseURL: alamat web untuk tautan di email (verifikasi, undangan).
func (s *Service) SetWebBaseURL(u string) { s.webBaseURL = strings.TrimRight(u, "/") }

func verifyKey(token string) string { return "hr:email-verify:" + crypto.HashToken(token) }

// SendEmailVerification mengirim tautan verifikasi ke email akun. Batas kirim ulang 1 menit.
func (s *Service) SendEmailVerification(ctx context.Context, accountID uuid.UUID) error {
	if !s.mailOn() {
		return ErrMailDisabled
	}
	var email string
	var verified *time.Time
	err := s.pool.QueryRow(ctx, `SELECT email, email_verified_at FROM accounts WHERE id=$1`, accountID).Scan(&email, &verified)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrBadCredentials
	}
	if err != nil {
		return err
	}
	if verified != nil {
		return nil
	}
	ok, err := s.rdb.SetNX(ctx, "hr:email-verify-wait:"+accountID.String(), 1, emailResendWait).Result()
	if err != nil {
		return err
	}
	if !ok {
		return ErrTooSoon
	}
	token, err := crypto.RandomToken(32)
	if err != nil {
		return err
	}
	if err := s.rdb.Set(ctx, verifyKey(token), accountID.String()+"|"+strings.ToLower(email), verifyTTL).Err(); err != nil {
		return err
	}
	link := s.webBaseURL + "/verify-email#token=" + url.QueryEscape(token)
	body := "Klik tautan berikut untuk memverifikasi email akun Eraya HR Anda:\n\n" + link +
		"\n\nTautan berlaku 24 jam dan hanya bisa dipakai sekali. Abaikan email ini bila Anda tidak memintanya."
	sendCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := s.mail.Send(sendCtx, email, "Verifikasi email akun Eraya HR", body); err != nil {
		slog.Warn("verifikasi email: kirim gagal", "err", err)
		s.rdb.Del(ctx, verifyKey(token), "hr:email-verify-wait:"+accountID.String())
		return ErrMailFailed
	}
	return nil
}

// VerifyEmail memakai token tautan (sekali pakai). Gagal bila email akun sudah berganti sejak tautan dikirim.
func (s *Service) VerifyEmail(ctx context.Context, token string) error {
	if s.rdb == nil || strings.TrimSpace(token) == "" {
		return ErrVerifyInvalid
	}
	val, err := s.rdb.GetDel(ctx, verifyKey(token)).Result()
	if err != nil {
		return ErrVerifyInvalid
	}
	id, email, _ := strings.Cut(val, "|")
	tag, err := s.pool.Exec(ctx, `UPDATE accounts SET email_verified_at=COALESCE(email_verified_at, now()), updated_at=now() WHERE id=$1 AND lower(email)=$2`, id, email)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrVerifyInvalid
	}
	if accountID, err := uuid.Parse(id); err == nil {
		s.PushIAS(uuid.Nil, accountID) // akses IAS yang menunggu verifikasi
	}
	return nil
}

// SecurityStatus: status verifikasi email & MFA untuk /me dan halaman profil.
type SecurityStatus struct {
	EmailVerified bool `json:"email_verified"`
	MFAEnabled    bool `json:"mfa_enabled"`
	HasPassword   bool `json:"has_password"`
	// Kunci layar dan batas tidak aktif web (lihat pin.go).
	HasPIN      bool   `json:"has_pin"`
	IdleAction  string `json:"idle_action"` // lock atau logout
	IdleMinutes int    `json:"idle_minutes"`
}

func (s *Service) Security(ctx context.Context, accountID uuid.UUID) (SecurityStatus, error) {
	var st SecurityStatus
	err := s.pool.QueryRow(ctx, `SELECT email_verified_at IS NOT NULL, totp_enabled_at IS NOT NULL, password_hash IS NOT NULL, pin_hash IS NOT NULL, idle_action, idle_minutes
		FROM accounts WHERE id=$1`, accountID).
		Scan(&st.EmailVerified, &st.MFAEnabled, &st.HasPassword, &st.HasPIN, &st.IdleAction, &st.IdleMinutes)
	return st, err
}

// ---- TOTP ----

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// totpCode menghitung kode TOTP 6 digit untuk langkah waktu tertentu (RFC 6238 / 4226).
func totpCode(secret []byte, step int64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step))
	m := hmac.New(sha1.New, secret)
	m.Write(msg[:])
	sum := m.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	v := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", v%1_000_000)
}

// matchTOTP mencari langkah (toleransi ±1 = ±30 detik) yang cocok dan lebih baru dari langkah terakhir yang dipakai.
func matchTOTP(secret []byte, code string, now time.Time, lastStep int64) (int64, bool) {
	code = strings.TrimSpace(code)
	if len(code) != 6 {
		return 0, false
	}
	cur := now.Unix() / totpStep
	for _, st := range []int64{cur - 1, cur, cur + 1} {
		if st > lastStep && hmac.Equal([]byte(totpCode(secret, st)), []byte(code)) {
			return st, true
		}
	}
	return 0, false
}

type MFASetup struct {
	Secret     string `json:"secret"`
	OTPAuthURL string `json:"otpauth_url"`
	// QRCode: data URL PNG berisi otpauth_url untuk dipindai aplikasi autentikator.
	QRCode string `json:"qr_code"`
}

// SetupMFA membuat rahasia TOTP baru (belum aktif sampai EnableMFA dengan kode yang benar).
func (s *Service) SetupMFA(ctx context.Context, accountID uuid.UUID) (MFASetup, error) {
	var email string
	var enabled *time.Time
	if err := s.pool.QueryRow(ctx, `SELECT email, totp_enabled_at FROM accounts WHERE id=$1`, accountID).Scan(&email, &enabled); err != nil {
		return MFASetup{}, err
	}
	if enabled != nil {
		return MFASetup{}, ErrMFAState
	}
	secret := make([]byte, 20)
	if _, err := rand.Read(secret); err != nil {
		return MFASetup{}, err
	}
	enc, err := crypto.Seal(s.secret, secret)
	if err != nil {
		return MFASetup{}, err
	}
	if _, err := s.pool.Exec(ctx, `UPDATE accounts SET totp_secret_enc=$2, totp_last_step=0, updated_at=now() WHERE id=$1`, accountID, enc); err != nil {
		return MFASetup{}, err
	}
	sec := b32.EncodeToString(secret)
	app := brand.Name(ctx, s.pool)
	u := url.URL{Scheme: "otpauth", Host: "totp", Path: "/" + app + ":" + email,
		RawQuery: url.Values{"secret": {sec}, "issuer": {app}, "digits": {"6"}, "period": {"30"}}.Encode()}
	png, err := qrcode.Encode(u.String(), qrcode.Medium, 256)
	if err != nil {
		return MFASetup{}, err
	}
	return MFASetup{Secret: sec, OTPAuthURL: u.String(), QRCode: "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)}, nil
}

// checkTOTP memverifikasi kode untuk akun (dengan batas gagal per 15 menit bila Redis tersedia) dan mencatat langkahnya.
func (s *Service) checkTOTP(ctx context.Context, accountID uuid.UUID, code string, wantEnabled bool) error {
	failKey := "hr:totp-fail:" + accountID.String()
	if s.rdb != nil {
		if n, _ := s.rdb.Get(ctx, failKey).Int(); n >= totpMaxFails {
			return ErrMFALocked
		}
	}
	var enc []byte
	var enabled *time.Time
	var last int64
	if err := s.pool.QueryRow(ctx, `SELECT totp_secret_enc, totp_enabled_at, totp_last_step FROM accounts WHERE id=$1`, accountID).Scan(&enc, &enabled, &last); err != nil {
		return err
	}
	if enc == nil || (enabled != nil) != wantEnabled {
		return ErrMFAState
	}
	secret, err := crypto.Open(s.secret, enc)
	if err != nil {
		return err
	}
	step, ok := matchTOTP(secret, code, s.now(), last)
	if !ok {
		if s.rdb != nil {
			pipe := s.rdb.TxPipeline()
			pipe.Incr(ctx, failKey)
			pipe.Expire(ctx, failKey, totpLockWindow)
			_, _ = pipe.Exec(ctx)
		}
		return ErrMFAInvalid
	}
	// Bersyarat pada langkah lama agar dua permintaan serentak dengan kode sama tidak sama-sama lolos.
	tag, err := s.pool.Exec(ctx, `UPDATE accounts SET totp_last_step=$2 WHERE id=$1 AND totp_last_step=$3`, accountID, step, last)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrMFAInvalid
	}
	if s.rdb != nil {
		s.rdb.Del(ctx, failKey)
	}
	return nil
}

// EnableMFA mengaktifkan TOTP setelah kode pertama dari aplikasi autentikator cocok.
func (s *Service) EnableMFA(ctx context.Context, accountID uuid.UUID, code string) error {
	if err := s.checkTOTP(ctx, accountID, code, false); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx, `UPDATE accounts SET totp_enabled_at=now(), updated_at=now() WHERE id=$1`, accountID)
	return err
}

// DisableMFA mematikan TOTP; butuh kode yang sedang berlaku.
func (s *Service) DisableMFA(ctx context.Context, accountID uuid.UUID, code string) error {
	if err := s.checkTOTP(ctx, accountID, code, true); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx, `UPDATE accounts SET totp_secret_enc=NULL, totp_enabled_at=NULL, totp_last_step=0, updated_at=now() WHERE id=$1`, accountID)
	return err
}
