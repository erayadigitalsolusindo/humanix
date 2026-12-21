package approval

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/db"
)

// Alur supervisor → admin_hr dengan delegasi, diuji ke PostgreSQL sungguhan (skip bila env tes kosong).
func TestFlowDB(t *testing.T) {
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
	if err := owner.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('Approval Org') RETURNING id`).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID)
	if err := owner.QueryRow(ctx, `INSERT INTO companies (organization_id, name) VALUES ($1,'Approval Co') RETURNING id`, orgID).Scan(&co); err != nil {
		t.Fatal(err)
	}
	accs := make([]uuid.UUID, 4) // 0=karyawan, 1=atasan, 2=HR, 3=penerima delegasi
	for i := range accs {
		if err := owner.QueryRow(ctx, `INSERT INTO accounts (email, name) VALUES ($1,'Akun Uji') RETURNING id`, uuid.NewString()+"@apr.test").Scan(&accs[i]); err != nil {
			t.Fatal(err)
		}
	}
	defer owner.Exec(ctx, `DELETE FROM accounts WHERE id = ANY($1)`, accs)
	empAcc, supAcc, hrAcc, delAcc := accs[0], accs[1], accs[2], accs[3]

	var empID uuid.UUID
	reqA, reqB := uuid.New(), uuid.New()
	run := func(f func(tx pgx.Tx) error) error { return db.WithCompany(ctx, app, co, f) }
	if err := run(func(tx pgx.Tx) error {
		var supID uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, name, account_id) VALUES ($1,'S1','Atasan',$2) RETURNING id`, co, supAcc).Scan(&supID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, name, account_id, supervisor_id) VALUES ($1,'E1','Karyawan',$2,$3) RETURNING id`, co, empAcc, supID).Scan(&empID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO approval_flow_steps (company_id, request_type, step_no, approver_kind, approver_role) VALUES ($1,'leave',1,'supervisor',NULL),($1,'leave',2,'role','admin_hr')`, co); err != nil {
			return err
		}
		if err := Start(ctx, tx, co, TypeLeave, reqA, empID, "Cuti A"); err != nil {
			return err
		}
		return Start(ctx, tx, co, TypeLeave, reqB, empID, "Cuti B")
	}); err != nil {
		t.Fatal(err)
	}

	// Start mengirim notifikasi ke penyetuju tahap aktif (atasan langsung) untuk reqA & reqB.
	var notifCount int
	if err := run(func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE company_id=$1 AND account_id=$2 AND kind='approval.pending'`, co, supAcc).Scan(&notifCount)
	}); err != nil || notifCount != 2 {
		t.Fatalf("atasan harus menerima 2 notifikasi pending, dapat %d err=%v", notifCount, err)
	}

	decide := func(a Actor, req uuid.UUID) (bool, error) {
		var done bool
		err := run(func(tx pgx.Tx) error {
			var err error
			done, err = Decide(ctx, tx, co, a, TypeLeave, req, true, "")
			return err
		})
		return done, err
	}
	hr := Actor{AccountID: hrAcc, Role: "admin_hr", CanApprove: true}

	if _, err := decide(hr, reqA); !errors.Is(err, ErrForbidden) {
		t.Fatalf("HR di tahap atasan harus ditolak, dapat %v", err)
	}
	if done, err := decide(Actor{AccountID: supAcc, Role: "employee"}, reqA); err != nil || done {
		t.Fatalf("atasan tahap 1: done=%v err=%v", done, err)
	}
	svc := New(app)
	inbox, err := svc.Inbox(ctx, co, hr)
	if err != nil || len(inbox) != 1 || inbox[0].RequestID != reqA || inbox[0].StepNo != 2 || inbox[0].TotalSteps != 2 {
		t.Fatalf("kotak masuk HR harus berisi reqA tahap 2/2: %+v err=%v", inbox, err)
	}
	if _, err := decide(Actor{AccountID: empAcc, Role: "admin_hr"}, reqA); !errors.Is(err, ErrSelfApproval) {
		t.Fatalf("menyetujui pengajuan sendiri harus ditolak, dapat %v", err)
	}
	if done, err := decide(hr, reqA); err != nil || !done {
		t.Fatalf("HR tahap akhir: done=%v err=%v", done, err)
	}
	// Keputusan final mengirim notifikasi ke pengaju.
	if err := run(func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE company_id=$1 AND account_id=$2 AND kind='approval.approved' AND title='Cuti & izin disetujui'`, co, empAcc).Scan(&notifCount)
	}); err != nil || notifCount != 1 {
		t.Fatalf("pengaju harus menerima 1 notifikasi disetujui, dapat %d err=%v", notifCount, err)
	}

	// Delegasi atasan → akun lain yang berlaku hari ini.
	if _, err := decide(Actor{AccountID: delAcc, Role: "employee"}, reqB); !errors.Is(err, ErrForbidden) {
		t.Fatalf("tanpa delegasi harus ditolak, dapat %v", err)
	}
	if err := run(func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO approval_delegations (company_id, from_account_id, to_account_id, start_date, end_date) VALUES ($1,$2,$3,$4::date,$4::date)`, co, supAcc, delAcc, today())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if done, err := decide(Actor{AccountID: delAcc, Role: "employee"}, reqB); err != nil || done {
		t.Fatalf("penerima delegasi tahap 1: done=%v err=%v", done, err)
	}
	// Penolakan menutup tahap sisa.
	if err := run(func(tx pgx.Tx) error {
		done, err := Decide(ctx, tx, co, hr, TypeLeave, reqB, false, "tidak")
		if err == nil && !done {
			t.Error("penolakan harus final")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}

	// Jenis tanpa alur: perilaku lama, butuh izin modul:approve.
	if _, err := func() (bool, error) {
		var done bool
		err := run(func(tx pgx.Tx) error {
			var err error
			done, err = Decide(ctx, tx, co, Actor{AccountID: delAcc, Role: "employee"}, TypeOvertime, uuid.New(), true, "")
			return err
		})
		return done, err
	}(); !errors.Is(err, ErrForbidden) {
		t.Fatalf("tanpa alur & tanpa izin harus ditolak, dapat %v", err)
	}
	// Pengajuan tanpa alur → tahap 'permission', tampil di kotak masuk pemegang izin approve.
	reqC := uuid.New()
	if err := run(func(tx pgx.Tx) error { return Start(ctx, tx, co, TypeOvertime, reqC, empID, "Lembur C") }); err != nil {
		t.Fatal(err)
	}
	if got, _ := svc.Inbox(ctx, co, Actor{AccountID: hrAcc, Role: "admin_hr", Approvable: []string{TypeOvertime}}); len(got) != 1 || got[0].RequestID != reqC {
		t.Fatalf("kotak masuk pemegang overtime:approve harus berisi reqC: %+v", got)
	}
	if got, _ := svc.Inbox(ctx, co, Actor{AccountID: delAcc, Role: "employee", Approvable: []string{}}); len(got) != 0 {
		t.Fatalf("tanpa izin approve kotak masuk harus kosong: %+v", got)
	}
	if done, err := func() (bool, error) {
		var done bool
		err := run(func(tx pgx.Tx) error {
			var err error
			done, err = Decide(ctx, tx, co, hr, TypeOvertime, reqC, true, "")
			return err
		})
		return done, err
	}(); err != nil || !done {
		t.Fatalf("HR memutus tahap izin: done=%v err=%v", done, err)
	}
	steps, err := svc.Steps(ctx, co, TypeLeave, reqB)
	if err != nil || len(steps) != 2 || steps[0].Status != "approved" || steps[1].Status != "rejected" {
		t.Fatalf("riwayat reqB salah: %+v err=%v", steps, err)
	}
}
