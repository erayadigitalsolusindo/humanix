package directory

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"

	"github.com/google/uuid"

	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/crypto"
)

func TestResetOwnerPasswordDB(t *testing.T) {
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
	svc := New(app)
	const oldPW, newPW = "Rahasia123!", "SandiBaru456!"
	mail, staff := uuid.NewString()+"@reset.test", uuid.NewString()+"@reset.test"
	co, err := svc.Bootstrap(ctx, BootstrapInput{Email: mail, Name: "Pemilik", Password: oldPW, Company: "Reset"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = owner.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, co.OrganizationID)
		_, _ = owner.Exec(ctx, `DELETE FROM accounts WHERE email = ANY($1)`, []string{mail, staff})
	}()
	if _, err := owner.Exec(ctx, `INSERT INTO accounts (email, name) VALUES ($1, 'Staf')`, staff); err != nil {
		t.Fatal(err)
	}
	var id uuid.UUID
	if err := owner.QueryRow(ctx, `SELECT id FROM accounts WHERE email=$1`, mail).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, `INSERT INTO auth_sessions (account_id, company_id, refresh_hash, method, expires_at) VALUES ($1,$2,$3, 'password', now() + interval '1 day')`,
		id, co.ID, uuid.NewString()); err != nil {
		t.Fatal(err)
	}

	if list, err := svc.OwnerEmails(ctx); err != nil || !slices.Contains(list, mail) || slices.Contains(list, staff) {
		t.Errorf("daftar pemilik: %v %v", list, err)
	}
	if err := svc.ResetOwnerPassword(ctx, staff, newPW); !errors.Is(err, ErrNotOwner) {
		t.Errorf("bukan pemilik: %v", err)
	}
	if err := svc.ResetOwnerPassword(ctx, mail, "pendek"); err == nil {
		t.Error("sandi pendek diterima")
	}
	if err := svc.ResetOwnerPassword(ctx, " "+mail+" ", newPW); err != nil {
		t.Fatal(err)
	}
	var hash string
	var live, logs int
	if err := owner.QueryRow(ctx, `SELECT password_hash,
			(SELECT count(*) FROM auth_sessions WHERE account_id = a.id AND revoked_at IS NULL),
			(SELECT count(*) FROM activity_log WHERE company_id = $2 AND action = 'owner.password.reset')
		FROM accounts a WHERE id = $1`, id, co.ID).Scan(&hash, &live, &logs); err != nil {
		t.Fatal(err)
	}
	if !crypto.VerifyPassword(hash, newPW) || crypto.VerifyPassword(hash, oldPW) || live != 0 || logs != 1 {
		t.Errorf("sandi baru=%v sesi aktif=%d log=%d", crypto.VerifyPassword(hash, newPW), live, logs)
	}
}
