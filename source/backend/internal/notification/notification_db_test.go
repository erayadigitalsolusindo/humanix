package notification

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/db"
)

// TestNotificationDB: daftar, jumlah belum dibaca, tandai satu/semua, dan isolasi akun lain.
func TestNotificationDB(t *testing.T) {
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

	var orgID, co uuid.UUID
	if err := owner.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('Notif Org') RETURNING id`).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID)
	if err := owner.QueryRow(ctx, `INSERT INTO companies (organization_id, name) VALUES ($1,'Notif Co') RETURNING id`, orgID).Scan(&co); err != nil {
		t.Fatal(err)
	}
	accA, accB := uuid.New(), uuid.New()
	for _, a := range []uuid.UUID{accA, accB} {
		if _, err := owner.Exec(ctx, `INSERT INTO accounts (id, email, name) VALUES ($1,$2,'Akun Notif')`, a, a.String()+"@notif.test"); err != nil {
			t.Fatal(err)
		}
	}
	defer owner.Exec(ctx, `DELETE FROM accounts WHERE id = ANY($1)`, []uuid.UUID{accA, accB})

	// Dua notifikasi untuk akun A, satu untuk akun B.
	err = db.WithCompany(ctx, app, co, func(tx pgx.Tx) error {
		if err := Create(ctx, tx, co, []uuid.UUID{accA, accA, uuid.Nil}, "approval.pending", "Persetujuan menunggu: Cuti & izin", "Cuti tahunan", "/approvals"); err != nil {
			return err
		}
		if err := Create(ctx, tx, co, []uuid.UUID{accA}, "approval.approved", "Cuti & izin disetujui", "Cuti tahunan", "/leave"); err != nil {
			return err
		}
		return Create(ctx, tx, co, []uuid.UUID{accB}, "approval.pending", "Khusus B", "", "/approvals")
	})
	if err != nil {
		t.Fatal(err)
	}

	svc := New(app)
	items, unread, err := svc.List(ctx, co, accA, false, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || unread != 2 {
		t.Fatalf("akun A harus punya 2 notifikasi (2 belum dibaca), dapat %d (unread %d)", len(items), unread)
	}
	// Akun B tidak melihat notifikasi akun A.
	bItems, bUnread, err := svc.List(ctx, co, accB, false, 50)
	if err != nil || len(bItems) != 1 || bUnread != 1 {
		t.Fatalf("akun B harus punya 1 notifikasi, dapat %d (unread %d) err=%v", len(bItems), bUnread, err)
	}
	// Akun B tidak bisa menandai notifikasi akun A.
	if err := svc.MarkRead(ctx, co, accB, items[0].ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("tandai notifikasi akun lain harus ErrNotFound, dapat %v", err)
	}
	if err := svc.MarkRead(ctx, co, accA, items[0].ID); err != nil {
		t.Fatal(err)
	}
	// Idempoten: tandai ulang tidak menambah hitungan.
	if err := svc.MarkRead(ctx, co, accA, items[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, unread, err = svc.List(ctx, co, accA, true, 50); err != nil || unread != 1 {
		t.Fatalf("setelah tandai satu, unread harus 1, dapat %d err=%v", unread, err)
	}
	n, err := svc.MarkAllRead(ctx, co, accA)
	if err != nil || n != 1 {
		t.Fatalf("tandai semua harus 1 baris, dapat %d err=%v", n, err)
	}
	if _, unread, err = svc.List(ctx, co, accA, false, 50); err != nil || unread != 0 {
		t.Fatalf("setelah tandai semua, unread harus 0, dapat %d err=%v", unread, err)
	}
}
