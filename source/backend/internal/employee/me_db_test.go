package employee

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/db"
)

// Kontak dan foto sendiri: hanya mengubah karyawan yang tertaut ke akun, isian lain tetap.
func TestMyContactDB(t *testing.T) {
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

	var org, co, acc, stranger uuid.UUID
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(owner.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('Kontak Org') RETURNING id`).Scan(&org))
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, org)
	must(owner.QueryRow(ctx, `INSERT INTO companies (organization_id, name) VALUES ($1,'Kontak Co') RETURNING id`, org).Scan(&co))
	must(owner.QueryRow(ctx, `INSERT INTO accounts (email, name) VALUES ($1,'A') RETURNING id`, uuid.NewString()+"@kontak.test").Scan(&acc))
	must(owner.QueryRow(ctx, `INSERT INTO accounts (email, name) VALUES ($1,'B') RETURNING id`, uuid.NewString()+"@kontak.test").Scan(&stranger))
	defer owner.Exec(ctx, `DELETE FROM accounts WHERE id = ANY($1)`, []uuid.UUID{acc, stranger})

	var mine, other uuid.UUID
	must(db.WithCompany(ctx, app, co, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, name, nik, join_date, account_id) VALUES ($1,'K1','Satu','123','2024-01-01',$2) RETURNING id`, co, acc).Scan(&mine); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, name, phone, join_date) VALUES ($1,'K2','Dua','0800','2024-01-01') RETURNING id`, co).Scan(&other)
	}))

	svc := New(app)
	must(svc.SetMyContact(ctx, co, acc, ContactInput{Phone: " 0812 ", Address: "Jl. Mawar"}))
	e, err := svc.Get(ctx, co, mine)
	if err != nil || e.Phone != "0812" || e.Address != "Jl. Mawar" || e.NIK != "123" || e.Name != "Satu" {
		t.Fatalf("kontak: %+v, %v", e, err)
	}
	if e, err := svc.Get(ctx, co, other); err != nil || e.Phone != "0800" {
		t.Fatalf("karyawan lain berubah: %+v, %v", e, err)
	}
	if err := svc.SetMyContact(ctx, co, acc, ContactInput{Phone: strings.Repeat("1", 31)}); !isInputErr(err) {
		t.Fatalf("telepon terlalu panjang: %v", err)
	}
	if err := svc.SetMyContact(ctx, co, stranger, ContactInput{}); err != ErrNotLinked {
		t.Fatalf("akun belum tertaut: %v", err)
	}
}
