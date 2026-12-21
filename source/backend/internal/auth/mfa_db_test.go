package auth

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/crypto"
)

// HR-ORG-02: MFA TOTP — penyiapan, aktivasi dengan kode, login wajib kode, kode tidak bisa diputar ulang.
func TestMFALoginDB(t *testing.T) {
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
	email := uuid.NewString() + "@mfa.test"
	hash, _ := crypto.HashPassword("Rahasia123!")
	var accID uuid.UUID
	if err := owner.QueryRow(ctx, `INSERT INTO accounts (email, name, password_hash) VALUES ($1,'MFA',$2) RETURNING id`, email, hash).Scan(&accID); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM accounts WHERE id=$1`, accID)

	svc := New(app, []byte("0123456789abcdef0123456789abcdef"), time.Minute, time.Hour)
	now := time.Unix(1_900_000_000, 0).UTC()
	svc.now = func() time.Time { return now }
	setup, err := svc.SetupMFA(ctx, accID)
	if err != nil || setup.Secret == "" || !strings.HasPrefix(setup.QRCode, "data:image/png;base64,") {
		t.Fatalf("setup: %+v %v", setup, err)
	}
	secret, err := b32.DecodeString(setup.Secret)
	if err != nil {
		t.Fatal(err)
	}
	code := func() string { return totpCode(secret, now.Unix()/totpStep) }
	if err := svc.EnableMFA(ctx, accID, "000000"); !errors.Is(err, ErrMFAInvalid) && code() != "000000" {
		t.Fatalf("kode salah harus ditolak: %v", err)
	}
	if err := svc.EnableMFA(ctx, accID, code()); err != nil {
		t.Fatalf("aktifkan: %v", err)
	}
	if _, err := svc.LoginMFA(ctx, email, "Rahasia123!", ""); !errors.Is(err, ErrMFARequired) {
		t.Fatalf("login tanpa kode harus ErrMFARequired: %v", err)
	}
	if _, err := svc.LoginMFA(ctx, email, "Rahasia123!", code()); !errors.Is(err, ErrMFAInvalid) {
		t.Fatalf("kode yang sudah dipakai untuk aktivasi tidak boleh dipakai lagi: %v", err)
	}
	now = now.Add(30 * time.Second)
	if _, err := svc.LoginMFA(ctx, email, "Rahasia123!", code()); err != nil {
		t.Fatalf("login dengan kode: %v", err)
	}
	if _, err := svc.VerifyMember(ctx, uuid.New(), email, "Rahasia123!", ""); !errors.Is(err, ErrMFARequired) {
		t.Fatalf("login eksternal akun ber-MFA tanpa kode harus ErrMFARequired: %v", err)
	}
	now = now.Add(30 * time.Second)
	if err := svc.DisableMFA(ctx, accID, code()); err != nil {
		t.Fatalf("matikan: %v", err)
	}
	if _, err := svc.Login(ctx, email, "Rahasia123!"); err != nil {
		t.Fatalf("login setelah MFA mati: %v", err)
	}
}
