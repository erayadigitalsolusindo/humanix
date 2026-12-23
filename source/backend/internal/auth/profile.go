package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/redis/go-redis/v9"

	"eraya-hr/backend/internal/platform/crypto"
	"eraya-hr/backend/internal/platform/validate"
)

var (
	ErrEmailTaken    = errors.New("email sudah dipakai akun lain")
	ErrWrongPassword = errors.New("kata sandi saat ini salah")
	ErrMailDisabled  = errors.New("pengiriman email belum dikonfigurasi")
	ErrMailFailed    = errors.New("gagal mengirim email")
	ErrTooSoon       = errors.New("tunggu sebelum meminta kode lagi")
	ErrCodeInvalid   = errors.New("kode verifikasi salah atau kedaluwarsa")
)

const (
	emailCodeTTL      = 15 * time.Minute
	emailResendWait   = time.Minute
	emailCodeAttempts = 5
)

// Mailer adalah pengirim email (dipenuhi *notify.Mailer).
type Mailer interface {
	Enabled() bool
	Send(ctx context.Context, to, subject, body string) error
	SendBestEffort(to, subject, body string)
}

// SetEmailVerifier mengaktifkan ganti email berverifikasi kode (Redis) dan email pemberitahuan akun.
func (s *Service) SetEmailVerifier(rdb *redis.Client, m Mailer) { s.rdb, s.mail = rdb, m }

func (s *Service) mailOn() bool { return s.mail != nil && s.mail.Enabled() && s.rdb != nil }

// InputError: input profil/sandi tidak valid; Fields memetakan nama field ke pesan.
type InputError struct{ Fields validate.Errors }

func (e *InputError) Error() string { return "input tidak valid" }

type ProfileInput struct {
	Name string `json:"name"`
}

type EmailChangeInput struct {
	Email           string `json:"email"`
	CurrentPassword string `json:"current_password"`
}

type PasswordInput struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

// UpdateProfile mengubah nama akun sendiri. Email diganti lewat RequestEmailChange + ConfirmEmailChange.
func (s *Service) UpdateProfile(ctx context.Context, accountID uuid.UUID, in ProfileInput) (Account, error) {
	in.Name = strings.TrimSpace(in.Name)
	e := validate.Errors{}
	validate.Required(e, "name", in.Name)
	validate.MaxLen(e, "name", in.Name, 200)
	if !e.OK() {
		return Account{}, &InputError{Fields: e}
	}
	var acc Account
	err := s.pool.QueryRow(ctx, `UPDATE accounts SET name = $2, updated_at = now() WHERE id = $1 RETURNING id, name, email`,
		accountID, in.Name).Scan(&acc.ID, &acc.Name, &acc.Email)
	if errors.Is(err, pgx.ErrNoRows) {
		return Account{}, ErrBadCredentials
	}
	return acc, err
}

func emailChangeKey(accountID uuid.UUID) string { return "hr:email-change:" + accountID.String() }

// RequestEmailChange memeriksa kata sandi dan mengirim kode 6 digit ke email baru. Email baru baru
// dipakai setelah ConfirmEmailChange. Akun SSO tanpa kata sandi tidak diminta kata sandi.
func (s *Service) RequestEmailChange(ctx context.Context, accountID uuid.UUID, in EmailChangeInput) error {
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	e := validate.Errors{}
	validate.Required(e, "email", in.Email)
	if in.Email != "" && !validate.Email(in.Email) {
		e.Add("email", "format email tidak valid")
	}
	if !e.OK() {
		return &InputError{Fields: e}
	}
	if !s.mailOn() {
		return ErrMailDisabled
	}
	var cur string
	var hash *string
	var taken bool
	err := s.pool.QueryRow(ctx, `SELECT email, password_hash,
		EXISTS (SELECT 1 FROM accounts o WHERE lower(o.email) = $2 AND o.id <> a.id)
		FROM accounts a WHERE id = $1`, accountID, in.Email).Scan(&cur, &hash, &taken)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrBadCredentials
	}
	if err != nil {
		return err
	}
	if strings.EqualFold(cur, in.Email) {
		return &InputError{Fields: validate.Errors{"email": "sama dengan email sekarang"}}
	}
	if hash != nil && !crypto.VerifyPassword(*hash, in.CurrentPassword) {
		return ErrWrongPassword
	}
	if taken {
		return ErrEmailTaken
	}
	key := emailChangeKey(accountID)
	ok, err := s.rdb.SetNX(ctx, key+":wait", 1, emailResendWait).Result()
	if err != nil {
		return err
	}
	if !ok {
		return ErrTooSoon
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return err
	}
	code := fmt.Sprintf("%06d", n.Int64())
	pipe := s.rdb.TxPipeline()
	pipe.Del(ctx, key)
	pipe.HSet(ctx, key, "email", in.Email, "code", crypto.HashToken(accountID.String()+":"+code), "attempts", 0)
	pipe.Expire(ctx, key, emailCodeTTL)
	if _, err := pipe.Exec(ctx); err != nil {
		return err
	}
	sendCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	body := fmt.Sprintf("Kode verifikasi untuk mengganti email akun Eraya HR Anda: %s\n\n"+
		"Kode berlaku %d menit. Abaikan email ini bila Anda tidak meminta penggantian email.", code, int(emailCodeTTL.Minutes()))
	if err := s.mail.Send(sendCtx, in.Email, "Kode verifikasi ganti email Eraya HR", body); err != nil {
		slog.Warn("email change: kirim kode gagal", "err", err)
		s.rdb.Del(ctx, key, key+":wait")
		return ErrMailFailed
	}
	return nil
}

// ConfirmEmailChange mencocokkan kode lalu mengganti email. Maksimal 5 percobaan per kode.
// Email lama mendapat pemberitahuan.
func (s *Service) ConfirmEmailChange(ctx context.Context, accountID uuid.UUID, code string) (Account, error) {
	if !s.mailOn() {
		return Account{}, ErrMailDisabled
	}
	key := emailChangeKey(accountID)
	v, err := s.rdb.HGetAll(ctx, key).Result()
	if err != nil {
		return Account{}, err
	}
	if v["email"] == "" {
		return Account{}, ErrCodeInvalid
	}
	if n, err := s.rdb.HIncrBy(ctx, key, "attempts", 1).Result(); err != nil {
		return Account{}, err
	} else if n > emailCodeAttempts {
		s.rdb.Del(ctx, key)
		return Account{}, ErrCodeInvalid
	}
	want := crypto.HashToken(accountID.String() + ":" + strings.TrimSpace(code))
	if subtle.ConstantTimeCompare([]byte(want), []byte(v["code"])) != 1 {
		return Account{}, ErrCodeInvalid
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Account{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op setelah commit
	var old string
	if err := tx.QueryRow(ctx, `SELECT email FROM accounts WHERE id = $1 FOR UPDATE`, accountID).Scan(&old); err != nil {
		return Account{}, err
	}
	var acc Account
	err = tx.QueryRow(ctx, `UPDATE accounts SET email = $2, email_verified_at = now(), updated_at = now() WHERE id = $1 RETURNING id, name, email`,
		accountID, v["email"]).Scan(&acc.ID, &acc.Name, &acc.Email)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return Account{}, ErrEmailTaken
	}
	if err != nil {
		return Account{}, err
	}
	if err := ResendIAS(ctx, tx, accountID); err != nil {
		return Account{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Account{}, err
	}
	s.PushIAS(uuid.Nil, accountID)
	s.rdb.Del(ctx, key)
	s.mail.SendBestEffort(old, "Email akun Eraya HR diganti",
		fmt.Sprintf("Email masuk akun Eraya HR Anda telah diganti menjadi %s.\n\n"+
			"Bila ini bukan Anda, segera hubungi admin HR perusahaan Anda.", acc.Email))
	return acc, nil
}

// ChangePassword mengganti kata sandi. Akun yang sudah punya kata sandi wajib mengisi yang lama.
// Sesi lain milik akun ini dicabut; sesi yang dipakai sekarang tetap aktif. Email akun diberi tahu.
func (s *Service) ChangePassword(ctx context.Context, p Principal, in PasswordInput) error {
	e := validate.Errors{}
	if len(in.NewPassword) < 8 {
		e.Add("new_password", "minimal 8 karakter")
	}
	if !e.OK() {
		return &InputError{Fields: e}
	}
	hash, err := crypto.HashPassword(in.NewPassword)
	if err != nil {
		return err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op setelah commit

	var old *string
	var email string
	err = tx.QueryRow(ctx, `SELECT password_hash, email FROM accounts WHERE id = $1 FOR UPDATE`, p.AccountID).Scan(&old, &email)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrBadCredentials
	}
	if err != nil {
		return err
	}
	if old != nil && !crypto.VerifyPassword(*old, in.CurrentPassword) {
		return ErrWrongPassword
	}
	if _, err := tx.Exec(ctx, `UPDATE accounts SET password_hash = $2, updated_at = now() WHERE id = $1`, p.AccountID, hash); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE auth_sessions SET revoked_at = now() WHERE account_id = $1 AND id <> $2 AND revoked_at IS NULL`,
		p.AccountID, p.SessionID); err != nil {
		return err
	}
	// Sesi ini tetap masuk di HR, tetapi IAS yang dibuka dengan sandi lama ikut berakhir.
	if _, err := tx.Exec(ctx, `UPDATE auth_sessions SET ias_logout_at = now() WHERE id = $1 AND ias_company_id IS NOT NULL`, p.SessionID); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.PushIAS(uuid.Nil, p.AccountID)
	if s.mail != nil {
		s.mail.SendBestEffort(email, "Kata sandi Eraya HR diganti",
			"Kata sandi akun Eraya HR Anda baru saja diganti dan sesi di perangkat lain telah dikeluarkan.\n\n"+
				"Bila ini bukan Anda, segera hubungi admin HR perusahaan Anda.")
	}
	return nil
}
