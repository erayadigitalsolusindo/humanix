package approval

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/db"
)

// TestDelegationNotificationDB: penerima delegasi aktif mendapat notifikasi tahap milik pemberi delegasi,
// delegasi kedaluwarsa tidak, dan pengaju sendiri tetap tidak diberi tahu walau menjadi penerima delegasi.
func TestDelegationNotificationDB(t *testing.T) {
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
	if err := owner.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('Del Notif Org') RETURNING id`).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID)
	if err := owner.QueryRow(ctx, `INSERT INTO companies (organization_id, name) VALUES ($1,'Del Notif Co') RETURNING id`, orgID).Scan(&co); err != nil {
		t.Fatal(err)
	}
	// 0=emp (pengaju), 1=sup (atasan), 2=del (penerima delegasi), 3=hr (tahap 2), 4=old (delegasi kedaluwarsa)
	accs := make([]uuid.UUID, 5)
	for i := range accs {
		if err := owner.QueryRow(ctx, `INSERT INTO accounts (email, name) VALUES ($1,'Akun Delegasi') RETURNING id`, uuid.NewString()+"@del.test").Scan(&accs[i]); err != nil {
			t.Fatal(err)
		}
	}
	defer owner.Exec(ctx, `DELETE FROM accounts WHERE id = ANY($1)`, accs)
	empAcc, supAcc, delAcc, hrAcc, oldAcc := accs[0], accs[1], accs[2], accs[3], accs[4]

	run := func(f func(tx pgx.Tx) error) error { return db.WithCompany(ctx, app, co, f) }
	var empID, supID uuid.UUID
	reqA, reqB := uuid.New(), uuid.New()
	if err := run(func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, name, account_id) VALUES ($1,'D1','Atasan',$2) RETURNING id`, co, supAcc).Scan(&supID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, name, account_id, supervisor_id) VALUES ($1,'D2','Karyawan',$2,$3) RETURNING id`, co, empAcc, supID).Scan(&empID); err != nil {
			return err
		}
		// Tahap 1 atasan langsung (supervisor), tahap 2 akun HR.
		if _, err := tx.Exec(ctx, `INSERT INTO approval_flow_steps (company_id, request_type, step_no, approver_kind, approver_account_id)
			VALUES ($1,'leave',1,'supervisor',NULL),($1,'leave',2,'account',$2)`, co, hrAcc); err != nil {
			return err
		}
		// Delegasi kedaluwarsa (kemarin) sup → old.
		yesterday := time.Now().In(time.FixedZone("WIB", 7*3600)).AddDate(0, 0, -1).Format("2006-01-02")
		if _, err := tx.Exec(ctx, `INSERT INTO approval_delegations (company_id, from_account_id, to_account_id, start_date, end_date) VALUES ($1,$2,$3,$4::date,$4::date)`, co, supAcc, oldAcc, yesterday); err != nil {
			return err
		}
		return Start(ctx, tx, co, TypeLeave, reqA, empID, "Cuti A")
	}); err != nil {
		t.Fatal(err)
	}

	pending := func(acc uuid.UUID) int {
		t.Helper()
		var n int
		if err := run(func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE company_id=$1 AND account_id=$2 AND kind='approval.pending'`, co, acc).Scan(&n)
		}); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// Sebelum ada delegasi aktif: hanya atasan yang diberi tahu.
	if n := pending(supAcc); n != 1 {
		t.Fatalf("atasan harus menerima 1 notifikasi pending, dapat %d", n)
	}
	if n := pending(delAcc); n != 0 {
		t.Fatalf("belum ada delegasi: penerima delegasi harus 0 notifikasi, dapat %d", n)
	}
	if n := pending(oldAcc); n != 0 {
		t.Fatalf("delegasi kedaluwarsa tidak boleh dapat notifikasi, dapat %d", n)
	}

	// Delegasi aktif hari ini sup → del.
	if err := run(func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO approval_delegations (company_id, from_account_id, to_account_id, start_date, end_date) VALUES ($1,$2,$3,$4::date,$4::date)`, co, supAcc, delAcc, today())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := run(func(tx pgx.Tx) error { return Start(ctx, tx, co, TypeLeave, reqB, empID, "Cuti B") }); err != nil {
		t.Fatal(err)
	}
	if n := pending(supAcc); n != 2 {
		t.Fatalf("atasan harus menerima 2 notifikasi pending, dapat %d", n)
	}
	if n := pending(delAcc); n != 1 {
		t.Fatalf("penerima delegasi harus menerima 1 notifikasi pending, dapat %d", n)
	}
	if n := pending(oldAcc); n != 0 {
		t.Fatalf("delegasi kedaluwarsa tidak boleh dapat notifikasi, dapat %d", n)
	}
	if n := pending(empAcc); n != 0 {
		t.Fatalf("pengaju tidak boleh dapat notifikasi pending, dapat %d", n)
	}

	// Penerima delegasi melihat pengajuan di kotak masuk dan bisa memutus tahap atasan.
	svc := New(app)
	inbox, err := svc.Inbox(ctx, co, Actor{AccountID: delAcc, Role: "employee"})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, it := range inbox {
		if it.RequestID == reqB && it.StepNo == 1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("kotak masuk penerima delegasi harus memuat reqB tahap 1: %+v", inbox)
	}
	if err := run(func(tx pgx.Tx) error {
		done, err := Decide(ctx, tx, co, Actor{AccountID: delAcc, Role: "employee"}, TypeLeave, reqB, true, "")
		if err == nil && done {
			return &InputError{Fields: map[string]string{"step": "tahap 1 tidak boleh final"}}
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	// Tahap 2 aktif: HR diberi tahu; penerima delegasi tidak dapat notifikasi tambahan (delegasi hanya tahap atasan).
	if n := pending(hrAcc); n != 1 {
		t.Fatalf("HR tahap 2 harus menerima 1 notifikasi pending, dapat %d", n)
	}
	if n := pending(delAcc); n != 1 {
		t.Fatalf("penerima delegasi tidak boleh dapat notifikasi tahap berikutnya, dapat %d", n)
	}

	// Pengaju sendiri sebagai penerima delegasi tetap tidak diberi tahu.
	reqC := uuid.New()
	if err := run(func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO approval_delegations (company_id, from_account_id, to_account_id, start_date, end_date) VALUES ($1,$2,$3,$4::date,$4::date)`, co, supAcc, empAcc, today()); err != nil {
			return err
		}
		return Start(ctx, tx, co, TypeLeave, reqC, empID, "Cuti C")
	}); err != nil {
		t.Fatal(err)
	}
	if n := pending(empAcc); n != 0 {
		t.Fatalf("pengaju yang menjadi penerima delegasi tidak boleh dapat notifikasi pending, dapat %d", n)
	}
}
