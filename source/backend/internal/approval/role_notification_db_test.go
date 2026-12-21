package approval

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/db"
)

// TestRoleNotificationDB: notifikasi tahap peran (role) dan tahap izin (permission) sampai ke akun
// pemegang peran/izin yang tepat, bukan ke peran lain, dan tidak ke pengaju sendiri.
func TestRoleNotificationDB(t *testing.T) {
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
	if err := owner.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('Role Notif Org') RETURNING id`).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID)
	if err := owner.QueryRow(ctx, `INSERT INTO companies (organization_id, name) VALUES ($1,'Role Notif Co') RETURNING id`, orgID).Scan(&co); err != nil {
		t.Fatal(err)
	}
	// 0=emp (staff), 1=hrA (admin_hr), 2=hrB (admin_hr), 3=mgr (manager), 4=hrEmp (admin_hr, pengaju sendiri)
	accs := make([]uuid.UUID, 5)
	for i := range accs {
		if err := owner.QueryRow(ctx, `INSERT INTO accounts (email, name) VALUES ($1,'Akun Peran') RETURNING id`, uuid.NewString()+"@role.test").Scan(&accs[i]); err != nil {
			t.Fatal(err)
		}
	}
	defer owner.Exec(ctx, `DELETE FROM accounts WHERE id = ANY($1)`, accs)
	empAcc, hrA, hrB, mgrAcc, hrEmpAcc := accs[0], accs[1], accs[2], accs[3], accs[4]

	run := func(f func(tx pgx.Tx) error) error { return db.WithCompany(ctx, app, co, f) }
	var empID, hrEmpID, reqA, reqB, reqC, reqD uuid.UUID
	reqA, reqB, reqC, reqD = uuid.New(), uuid.New(), uuid.New(), uuid.New()
	if err := run(func(tx pgx.Tx) error {
		roleIDs := map[string]uuid.UUID{}
		for _, name := range []string{"admin_hr", "manager", "staff"} {
			var id uuid.UUID
			if err := tx.QueryRow(ctx, `INSERT INTO roles (company_id, name) VALUES ($1,$2) RETURNING id`, co, name).Scan(&id); err != nil {
				return err
			}
			roleIDs[name] = id
		}
		for _, m := range []struct {
			acc  uuid.UUID
			role string
		}{{empAcc, "staff"}, {hrA, "admin_hr"}, {hrB, "admin_hr"}, {mgrAcc, "manager"}, {hrEmpAcc, "admin_hr"}} {
			if _, err := tx.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id) VALUES ($1,$2,$3)`, co, m.acc, roleIDs[m.role]); err != nil {
				return err
			}
		}
		// Hanya admin_hr yang boleh approve modul overtime (cuti tidak diberi izin approve).
		if _, err := tx.Exec(ctx, `INSERT INTO role_permissions (role_id, company_id, module, action) VALUES ($1,$2,'overtime','approve')`, roleIDs["admin_hr"], co); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, name, account_id) VALUES ($1,'E1','Karyawan',$2) RETURNING id`, co, empAcc).Scan(&empID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, name, account_id) VALUES ($1,'E2','HR Pengaju',$2) RETURNING id`, co, hrEmpAcc).Scan(&hrEmpID); err != nil {
			return err
		}
		// Alur cuti: tahap 1 peran admin_hr, tahap 2 peran manager.
		if _, err := tx.Exec(ctx, `INSERT INTO approval_flow_steps (company_id, request_type, step_no, approver_kind, approver_role)
			VALUES ($1,'leave',1,'role','admin_hr'),($1,'leave',2,'role','manager')`, co); err != nil {
			return err
		}
		return Start(ctx, tx, co, TypeLeave, reqA, empID, "Cuti A")
	}); err != nil {
		t.Fatal(err)
	}

	pending := func(acc uuid.UUID) int {
		var n int
		if err := run(func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE company_id=$1 AND account_id=$2 AND kind='approval.pending'`, co, acc).Scan(&n)
		}); err != nil {
			t.Fatal(err)
		}
		return n
	}
	matched := func(acc uuid.UUID, kind, title string) int {
		var n int
		if err := run(func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE company_id=$1 AND account_id=$2 AND kind=$3 AND title=$4`, co, acc, kind, title).Scan(&n)
		}); err != nil {
			t.Fatal(err)
		}
		return n
	}
	expect := func(stage string, acc uuid.UUID, want int) {
		t.Helper()
		if got := pending(acc); got != want {
			t.Fatalf("%s: notifikasi pending akun harus %d, dapat %d", stage, want, got)
		}
	}
	svc := New(app)
	inboxLen := func(a Actor) int {
		t.Helper()
		got, err := svc.Inbox(ctx, co, a)
		if err != nil {
			t.Fatal(err)
		}
		return len(got)
	}
	decide := func(a Actor, req uuid.UUID, approve bool) bool {
		t.Helper()
		var done bool
		if err := run(func(tx pgx.Tx) error {
			var err error
			done, err = Decide(ctx, tx, co, a, TypeLeave, req, approve, "")
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return done
	}

	// Tahap 1 (peran admin_hr): dua pemegang peran dapat notifikasi, peran lain dan pengaju tidak.
	expect("reqA tahap 1 hrA", hrA, 1)
	expect("reqA tahap 1 hrB", hrB, 1)
	expect("reqA tahap 1 manager", mgrAcc, 0)
	expect("reqA tahap 1 pengaju", empAcc, 0)
	if n := matched(hrA, "approval.pending", "Persetujuan menunggu: Cuti & izin"); n != 1 {
		t.Fatalf("judul notifikasi pending cuti salah, dapat %d", n)
	}
	if n := inboxLen(Actor{AccountID: hrA, Role: "admin_hr"}); n != 1 {
		t.Fatalf("kotak masuk hrA harus 1, dapat %d", n)
	}
	if n := inboxLen(Actor{AccountID: mgrAcc, Role: "manager"}); n != 0 {
		t.Fatalf("kotak masuk manager sebelum tahapnya harus 0, dapat %d", n)
	}

	// Setelah tahap 1 disetujui: tahap 2 (peran manager) aktif, hanya manager yang diberi tahu.
	if done := decide(Actor{AccountID: hrA, Role: "admin_hr"}, reqA, true); done {
		t.Fatal("tahap 1 dari 2 tidak boleh final")
	}
	expect("reqA tahap 2 hrA", hrA, 1)
	expect("reqA tahap 2 hrB", hrB, 1)
	expect("reqA tahap 2 manager", mgrAcc, 1)
	expect("reqA tahap 2 pengaju", empAcc, 0)
	if n := inboxLen(Actor{AccountID: mgrAcc, Role: "manager"}); n != 1 {
		t.Fatalf("kotak masuk manager di tahap 2 harus 1, dapat %d", n)
	}

	// Tahap akhir disetujui manager: pengaju diberi tahu "disetujui", tidak ada pending baru.
	if done := decide(Actor{AccountID: mgrAcc, Role: "manager"}, reqA, true); !done {
		t.Fatal("tahap 2 dari 2 harus final")
	}
	if n := matched(empAcc, "approval.approved", "Cuti & izin disetujui"); n != 1 {
		t.Fatalf("pengaju harus menerima 1 notifikasi disetujui, dapat %d", n)
	}
	expect("reqA selesai manager", mgrAcc, 1)

	// Tanpa alur (lembur) → tahap 'permission': hanya pemegang izin overtime:approve.
	if err := run(func(tx pgx.Tx) error { return Start(ctx, tx, co, TypeOvertime, reqB, empID, "Lembur B") }); err != nil {
		t.Fatal(err)
	}
	expect("reqB izin hrA", hrA, 2)
	expect("reqB izin hrB", hrB, 2)
	expect("reqB izin manager", mgrAcc, 1)
	expect("reqB izin pengaju", empAcc, 0)
	if n := matched(hrB, "approval.pending", "Persetujuan menunggu: Lembur"); n != 1 {
		t.Fatalf("judul notifikasi pending lembur salah, dapat %d", n)
	}
	if n := inboxLen(Actor{AccountID: hrA, Role: "admin_hr", Approvable: []string{TypeOvertime}}); n != 1 {
		t.Fatalf("kotak masuk pemegang izin lembur harus 1, dapat %d", n)
	}

	// Pengaju yang memegang peran admin_hr tidak diberi tahu pengajuannya sendiri
	// (tahap peran maupun tahap izin); rekan peran lain tetap diberi tahu.
	// Baseline: hrEmp menerima reqA (tahap peran admin_hr) dan reqB (tahap izin overtime).
	expect("baseline hrEmp (reqA peran + reqB izin)", hrEmpAcc, 2)
	if err := run(func(tx pgx.Tx) error { return Start(ctx, tx, co, TypeLeave, reqC, hrEmpID, "Cuti HR") }); err != nil {
		t.Fatal(err)
	}
	expect("reqC peran hrA", hrA, 3)
	expect("reqC peran pengaju HR (tidak bertambah)", hrEmpAcc, 2)
	expect("reqC peran rekan pengaju (hrB)", hrB, 3)
	if err := run(func(tx pgx.Tx) error { return Start(ctx, tx, co, TypeOvertime, reqD, hrEmpID, "Lembur HR") }); err != nil {
		t.Fatal(err)
	}
	expect("reqD izin hrA", hrA, 4)
	expect("reqD izin pengaju HR (tidak bertambah)", hrEmpAcc, 2)
	expect("reqD izin rekan pengaju (hrB)", hrB, 4)
	expect("reqD izin manager", mgrAcc, 1)
}
