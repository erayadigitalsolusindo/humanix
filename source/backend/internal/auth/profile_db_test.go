package auth

import (
	"context"
	"errors"
	"os"
	"regexp"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/crypto"
)

// Ubah profil & kata sandi sendiri: verifikasi kata sandi lama, email unik, sesi lain dicabut.
func TestProfileDB(t *testing.T) {
	appDSN, ownerDSN := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_DATABASE_OWNER_URL")
	if appDSN == "" || ownerDSN == "" {
		t.Skip("TEST_DATABASE_URL / TEST_DATABASE_OWNER_URL not set")
	}
	ctx := context.Background()
	if err := db.Migrate(ctx, ownerDSN); err != nil {
		t.Fatal(err)
	}
	owner, err := db.Connect(ctx, ownerDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	app, err := db.Connect(ctx, appDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()

	suffix := uuid.NewString()[:8]
	email := "profil-" + suffix + "@contoh.id"
	other := "lain-" + suffix + "@contoh.id"
	hash, err := crypto.HashPassword("Rahasia123!")
	if err != nil {
		t.Fatal(err)
	}
	var accID, otherID uuid.UUID
	if err := owner.QueryRow(ctx, `INSERT INTO accounts (email, name, password_hash) VALUES ($1, 'Profil', $2) RETURNING id`, email, hash).Scan(&accID); err != nil {
		t.Fatal(err)
	}
	if err := owner.QueryRow(ctx, `INSERT INTO accounts (email, name, password_hash) VALUES ($1, 'Lain', $2) RETURNING id`, other, hash).Scan(&otherID); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM accounts WHERE id = ANY($1)`, []uuid.UUID{accID, otherID})

	svc := New(app, []byte("test-secret-profile-0123456789"), time.Minute, time.Hour)

	acc, err := svc.UpdateProfile(ctx, accID, ProfileInput{Name: "  Nama Baru "})
	if err != nil || acc.Name != "Nama Baru" || acc.Email != email {
		t.Fatalf("ubah nama: %+v, %v", acc, err)
	}
	if _, err := svc.UpdateProfile(ctx, accID, ProfileInput{Name: " "}); !isInput(err) {
		t.Fatalf("nama kosong: got %v", err)
	}

	newEmail := "baru-" + suffix + "@contoh.id"
	if err := svc.RequestEmailChange(ctx, accID, EmailChangeInput{Email: newEmail, CurrentPassword: "Rahasia123!"}); err != ErrMailDisabled {
		t.Fatalf("tanpa SMTP: got %v, want ErrMailDisabled", err)
	}
	if redisURL := os.Getenv("TEST_REDIS_URL"); redisURL == "" {
		t.Log("TEST_REDIS_URL kosong: uji ganti email dilewati")
	} else {
		opt, err := redis.ParseURL(redisURL)
		if err != nil {
			t.Fatal(err)
		}
		rdb := redis.NewClient(opt)
		defer rdb.Close()
		defer rdb.Del(ctx, emailChangeKey(accID), emailChangeKey(accID)+":wait")
		fm := &fakeMailer{}
		svc.SetEmailVerifier(rdb, fm)

		if err := svc.RequestEmailChange(ctx, accID, EmailChangeInput{Email: other, CurrentPassword: "Rahasia123!"}); err != ErrEmailTaken {
			t.Fatalf("email dipakai akun lain: got %v, want ErrEmailTaken", err)
		}
		if err := svc.RequestEmailChange(ctx, accID, EmailChangeInput{Email: newEmail, CurrentPassword: "salah"}); err != ErrWrongPassword {
			t.Fatalf("kata sandi salah: got %v, want ErrWrongPassword", err)
		}
		if err := svc.RequestEmailChange(ctx, accID, EmailChangeInput{Email: email}); !isInput(err) {
			t.Fatalf("email sama: got %v", err)
		}
		if err := svc.RequestEmailChange(ctx, accID, EmailChangeInput{Email: newEmail, CurrentPassword: "Rahasia123!"}); err != nil {
			t.Fatalf("minta kode: %v", err)
		}
		if fm.to != newEmail || len(fm.code) != 6 {
			t.Fatalf("kode harus dikirim ke email baru: to=%q code=%q", fm.to, fm.code)
		}
		if err := svc.RequestEmailChange(ctx, accID, EmailChangeInput{Email: newEmail, CurrentPassword: "Rahasia123!"}); err != ErrTooSoon {
			t.Fatalf("kirim ulang < 1 menit: got %v, want ErrTooSoon", err)
		}
		wrong := "000000"
		if fm.code == wrong {
			wrong = "111111"
		}
		if _, err := svc.ConfirmEmailChange(ctx, accID, wrong); err != ErrCodeInvalid {
			t.Fatalf("kode salah: got %v", err)
		}
		acc, err := svc.ConfirmEmailChange(ctx, accID, fm.code)
		if err != nil || acc.Email != newEmail {
			t.Fatalf("konfirmasi: %+v, %v", acc, err)
		}
		if fm.notified != email {
			t.Fatalf("email lama harus diberi tahu, got %q", fm.notified)
		}
		if _, err := svc.ConfirmEmailChange(ctx, accID, fm.code); err != ErrCodeInvalid {
			t.Fatalf("kode sekali pakai: got %v", err)
		}
	}

	if _, _, err := svc.newSession(ctx, accID, nil, "password"); err != nil {
		t.Fatal(err)
	}
	keep, _, err := svc.newSession(ctx, accID, nil, "password")
	if err != nil {
		t.Fatal(err)
	}
	p := Principal{AccountID: accID, SessionID: keep}
	if err := svc.ChangePassword(ctx, p, PasswordInput{CurrentPassword: "salah", NewPassword: "Baru12345!"}); err != ErrWrongPassword {
		t.Fatalf("sandi lama salah: got %v", err)
	}
	if err := svc.ChangePassword(ctx, p, PasswordInput{CurrentPassword: "Rahasia123!", NewPassword: "pendek"}); err == nil {
		t.Fatal("sandi baru < 8 karakter seharusnya ditolak")
	}
	if err := svc.ChangePassword(ctx, p, PasswordInput{CurrentPassword: "Rahasia123!", NewPassword: "Baru12345!"}); err != nil {
		t.Fatalf("ganti sandi: %v", err)
	}
	var active int
	if err := app.QueryRow(ctx, `SELECT count(*) FROM auth_sessions WHERE account_id = $1 AND revoked_at IS NULL`, accID).Scan(&active); err != nil {
		t.Fatal(err)
	}
	if active != 1 {
		t.Fatalf("sesi aktif setelah ganti sandi = %d, want 1 (sesi sekarang saja)", active)
	}
	var stored string
	if err := app.QueryRow(ctx, `SELECT password_hash FROM accounts WHERE id = $1`, accID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if !crypto.VerifyPassword(stored, "Baru12345!") {
		t.Fatal("kata sandi baru tidak tersimpan")
	}
}

func isInput(err error) bool {
	var ie *InputError
	return errors.As(err, &ie)
}

// fakeMailer menangkap kode verifikasi dan alamat pemberitahuan.
type fakeMailer struct{ to, code, notified string }

func (f *fakeMailer) Enabled() bool { return true }

func (f *fakeMailer) Send(_ context.Context, to, _, body string) error {
	f.to, f.code = to, regexp.MustCompile(`\d{6}`).FindString(body)
	return nil
}

func (f *fakeMailer) SendBestEffort(to, _, _ string) {
	if f.notified == "" {
		f.notified = to
	}
}
