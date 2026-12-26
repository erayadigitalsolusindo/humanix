package auth

import (
	"context"
	"errors"
	"net/http"
	"regexp"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/platform/crypto"
	"eraya-hr/backend/internal/platform/httpx"
	"eraya-hr/backend/internal/platform/validate"
)

// Kunci layar web dan batas tidak aktif per akun; perilakunya sama dengan IAS (internal/auth/pin.go di sana).

var (
	ErrPINInvalid = errors.New("PIN salah")
	ErrPINNotSet  = errors.New("PIN belum dibuat")
	ErrPINLocked  = errors.New("terlalu banyak percobaan PIN")
	pinRe         = regexp.MustCompile(`^\d{6}$`)
)

const (
	pinMaxTries = 10        // per 15 menit (loginWindow)
	pinPrefix   = "hr-pin:" // crypto.HashPassword menolak masukan di bawah 8 karakter
)

// tryPIN menghitung percobaan sebelum PIN dicocokkan, agar permintaan serentak tidak lolos; PIN benar menghapus hitungan.
func (s *Service) tryPIN(ctx context.Context, accountID uuid.UUID, pin, hash string) error {
	key := "hr:pin-fail:" + accountID.String()
	if _, err := s.hitLogin(ctx, key, pinMaxTries); err != nil {
		return ErrPINLocked
	}
	if !crypto.VerifyPassword(hash, pinPrefix+pin) {
		return ErrPINInvalid
	}
	s.clearLogin(ctx, key)
	return nil
}

// SetPIN membuat atau mengganti PIN kunci layar. Mengganti wajib menyertakan PIN lama.
func (s *Service) SetPIN(ctx context.Context, accountID uuid.UUID, oldPIN, newPIN string) error {
	if !pinRe.MatchString(newPIN) {
		return &InputError{Fields: validate.Errors{"new": "harus 6 angka"}}
	}
	hash, err := crypto.HashPassword(pinPrefix + newPIN)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var old *string
		if err := tx.QueryRow(ctx, `SELECT pin_hash FROM accounts WHERE id = $1 FOR UPDATE`, accountID).Scan(&old); err != nil {
			return err
		}
		if old != nil {
			if err := s.tryPIN(ctx, accountID, oldPIN, *old); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `UPDATE accounts SET pin_hash = $2, updated_at = now() WHERE id = $1`, accountID, hash)
		return err
	})
}

// VerifyPIN membuka kunci layar.
func (s *Service) VerifyPIN(ctx context.Context, accountID uuid.UUID, pin string) error {
	var hash *string
	if err := s.pool.QueryRow(ctx, `SELECT pin_hash FROM accounts WHERE id = $1`, accountID).Scan(&hash); err != nil {
		return err
	}
	if hash == nil {
		return ErrPINNotSet
	}
	return s.tryPIN(ctx, accountID, pin, *hash)
}

// SetIdle mengatur lama tanpa aktivitas (5-480 menit) sebelum sesi web habis dan yang terjadi sesudahnya: "lock" atau "logout".
func (s *Service) SetIdle(ctx context.Context, accountID uuid.UUID, action string, minutes int) error {
	e := validate.Errors{}
	if action != "lock" && action != "logout" {
		e.Add("action", "harus lock atau logout")
	}
	if minutes < 5 || minutes > 480 {
		e.Add("minutes", "harus 5 sampai 480 menit")
	}
	if !e.OK() {
		return &InputError{Fields: e}
	}
	_, err := s.pool.Exec(ctx, `UPDATE accounts SET idle_action = $2, idle_minutes = $3, updated_at = now() WHERE id = $1`, accountID, action, minutes)
	return err
}

// lockRoute membaca body, menjalankan fn untuk akun sendiri, dan menulis hasilnya.
func lockRoute[T any](w http.ResponseWriter, r *http.Request, fn func(id uuid.UUID, in T) error) {
	p, _ := From(r.Context())
	var in T
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
		return
	}
	if err := fn(p.AccountID, in); err != nil {
		writeProfileErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) setPIN(w http.ResponseWriter, r *http.Request) {
	type input struct {
		Old string `json:"old"`
		New string `json:"new"`
	}
	lockRoute(w, r, func(id uuid.UUID, in input) error { return h.svc.SetPIN(r.Context(), id, in.Old, in.New) })
}

func (h *Handler) verifyPIN(w http.ResponseWriter, r *http.Request) {
	type input struct {
		PIN string `json:"pin"`
	}
	lockRoute(w, r, func(id uuid.UUID, in input) error { return h.svc.VerifyPIN(r.Context(), id, in.PIN) })
}

func (h *Handler) setIdle(w http.ResponseWriter, r *http.Request) {
	type input struct {
		Action  string `json:"action"`
		Minutes int    `json:"minutes"`
	}
	lockRoute(w, r, func(id uuid.UUID, in input) error { return h.svc.SetIdle(r.Context(), id, in.Action, in.Minutes) })
}
