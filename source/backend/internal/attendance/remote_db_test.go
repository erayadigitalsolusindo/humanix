package attendance

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/approval"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/employee"
	"eraya-hr/backend/internal/org"
	"eraya-hr/backend/internal/platform/clock"
)

func TestRemoteWorkCheck(t *testing.T) {
	const today = "2026-12-24"
	for _, c := range []struct {
		kind, start, end, reason, field string
	}{
		{"wfh", today, today, "x", ""},
		{"wfa", today, "2027-12-24", "x", ""}, // tepat 366 hari
		{"wfa", today, "2027-12-25", "x", "end_date"},
		{"wfh", "2026-12-23", today, "x", "start_date"},
		{"wfh", "2026-12-26", "2026-12-25", "x", "end_date"},
		{"kantor", today, today, "x", "kind"},
		{"wfh", today, today, "  ", "reason"},
		{"wfh", "", today, "x", "start_date"},
	} {
		in := RemoteWorkInput{Kind: c.kind, StartDate: c.start, EndDate: c.end, Reason: c.reason}
		e := in.check(today)
		if _, bad := e[c.field]; (c.field == "") != e.OK() || (c.field != "" && !bad) {
			t.Errorf("%+v = %v", c, e)
		}
	}
}

// Izin WFH/WFA berlaku hanya setelah disetujui dan hanya di rentang tanggalnya, walau departemen tidak diizinkan.
func TestRemoteWorkDB(t *testing.T) {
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

	var orgID, co, other, acc, hrAcc, emp, emp2 uuid.UUID
	if err := owner.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('Remote Org') RETURNING id`).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID)
	for _, dst := range []*uuid.UUID{&co, &other} {
		if err := owner.QueryRow(ctx, `INSERT INTO companies (organization_id, name) VALUES ($1,'Remote Co') RETURNING id`, orgID).Scan(dst); err != nil {
			t.Fatal(err)
		}
	}
	for _, dst := range []*uuid.UUID{&acc, &hrAcc} {
		if err := owner.QueryRow(ctx, `INSERT INTO accounts (email, name) VALUES ($1,'Uji') RETURNING id`, uuid.NewString()+"@remote.test").Scan(dst); err != nil {
			t.Fatal(err)
		}
	}
	defer owner.Exec(ctx, `DELETE FROM accounts WHERE id = ANY($1)`, []uuid.UUID{acc, hrAcc})
	run := func(f func(tx pgx.Tx) error) {
		t.Helper()
		if err := db.WithCompany(ctx, app, co, f); err != nil {
			t.Fatal(err)
		}
	}
	run(func(tx pgx.Tx) error {
		var dept uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO departments (company_id, code, name) VALUES ($1,'D','Tanpa WFH') RETURNING id`, co).Scan(&dept); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO attendance_locations (company_id, name, latitude, longitude, radius_m) VALUES ($1,'Kantor',-6.9,107.6,100)`, co); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, name, account_id, department_id) VALUES ($1,'1','Ani',$2,$3) RETURNING id`, co, acc, dept).Scan(&emp); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, name) VALUES ($1,'2','Budi') RETURNING id`, co).Scan(&emp2)
	})

	svc := New(app, org.New(app), employee.New(app))
	hr := approval.Actor{AccountID: hrAcc, Role: "admin_hr", CanApprove: true}
	punch := PunchInput{Latitude: -7.5, Longitude: 110, Selfie: "data:image/jpeg;base64,x"} // jauh dari kantor
	day := func(n int) string { return clock.Now().In(clock.Jakarta()).AddDate(0, 0, n).Format(time.DateOnly) }
	create := func(e uuid.UUID, from, to int) (RemoteWork, error) {
		return svc.CreateRemoteWork(ctx, co, acc, RemoteWorkInput{EmployeeID: e, Kind: "wfa", StartDate: day(from), EndDate: day(to), Reason: "Dinas"})
	}
	outside := func(label string) {
		t.Helper()
		var ge *GeofenceError
		if _, err := svc.CheckIn(ctx, co, acc, punch); !errors.As(err, &ge) {
			t.Fatalf("%s: harus ditolak geofence, dapat %v", label, err)
		}
		if info, err := svc.Today(ctx, co, acc); err != nil || info.WorkAnywhere {
			t.Fatalf("%s: work_anywhere harus false, err=%v", label, err)
		}
	}

	outside("tanpa pengajuan")
	rw, err := create(emp, 0, 2)
	if err != nil || rw.Status != "pending" || rw.EmployeeName != "Ani" {
		t.Fatalf("buat: %+v %v", rw, err)
	}
	outside("belum disetujui")
	if _, err := create(emp, 2, 5); !errors.Is(err, ErrRemoteOverlap) {
		t.Fatalf("bentrok harus ditolak, dapat %v", err)
	}
	if _, err := svc.ReviewRemoteWork(ctx, co, rw.ID, approval.Actor{AccountID: acc, Role: "employee", CanApprove: true}, true, ""); !errors.Is(err, approval.ErrSelfApproval) {
		t.Fatalf("menyetujui sendiri harus ditolak, dapat %v", err)
	}
	if rw, err = svc.ReviewRemoteWork(ctx, co, rw.ID, hr, true, "ok"); err != nil || rw.Status != "approved" {
		t.Fatalf("setujui: %+v %v", rw, err)
	}
	if _, err := svc.CancelRemoteWork(ctx, co, acc, rw.ID, &emp); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("karyawan tidak boleh membatalkan yang sudah disetujui, dapat %v", err)
	}
	if _, err := svc.CancelRemoteWork(ctx, co, hrAcc, rw.ID, nil); err != nil {
		t.Fatalf("HR mencabut izin: %v", err)
	}
	outside("izin dicabut")

	// Izin yang baru mulai besok belum berlaku hari ini.
	next, err := create(emp, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ReviewRemoteWork(ctx, co, next.ID, hr, true, ""); err != nil {
		t.Fatal(err)
	}
	outside("baru mulai besok")

	now, err := create(emp, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ReviewRemoteWork(ctx, co, now.ID, hr, true, ""); err != nil {
		t.Fatal(err)
	}
	if info, err := svc.Today(ctx, co, acc); err != nil || !info.WorkAnywhere {
		t.Fatalf("today: %+v %v", info, err)
	}
	rec, err := svc.CheckIn(ctx, co, acc, punch)
	if err != nil || !rec.WFH {
		t.Fatalf("masuk WFA: %+v %v", rec, err)
	}
	if _, err := svc.CheckOut(ctx, co, acc, punch); err != nil {
		t.Fatalf("pulang WFA: %v", err)
	}

	// Izin kemarin hanya berlaku untuk rentang yang mencakup kemarin (pulang shift malam).
	run(func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO remote_work_requests (company_id, employee_id, kind, start_date, end_date, reason, status) VALUES ($1,$2,'wfh',$3::date,$3::date,'x','approved')`, co, emp2, day(-1))
		return err
	})
	ref := employee.EmployeeRef{ID: emp2}
	if ok, err := svc.canWorkAnywhere(ctx, co, ref, day(0), day(0)); err != nil || ok {
		t.Fatalf("izin kemarin tidak berlaku hari ini: %v %v", ok, err)
	}
	if ok, err := svc.canWorkAnywhere(ctx, co, ref, day(-1), day(0)); err != nil || !ok {
		t.Fatalf("shift malam: %v %v", ok, err)
	}

	// Paginasi kursor: 120 baris dengan created_at sama tetap lengkap dan tidak ganda.
	run(func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO remote_work_requests (company_id, employee_id, kind, start_date, end_date, reason, status)
			SELECT $1,$2,'wfh','2020-01-01','2020-01-01','x','rejected' FROM generate_series(1,120)`, co, emp2)
		return err
	})
	seen, f := map[uuid.UUID]bool{}, RemoteFilter{Status: "rejected", Search: "bud"}
	for pages := 1; ; pages++ {
		items, more, err := svc.ListRemoteWork(ctx, co, f)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range items {
			seen[x.ID] = true
		}
		if !more {
			if pages != 3 {
				t.Errorf("harus 3 halaman, dapat %d", pages)
			}
			break
		}
		f.Before = &items[len(items)-1].ID
	}
	if len(seen) != 120 {
		t.Errorf("harus 120 baris unik, dapat %d", len(seen))
	}
	if items, _, err := svc.ListRemoteWork(ctx, co, RemoteFilter{EmployeeID: &emp}); err != nil || len(items) != 3 {
		t.Errorf("milik sendiri: %d %v", len(items), err)
	}

	// Hapus: hanya yang selesai; yang aktif, menunggu, dan milik perusahaan lain tetap ada.
	if err := svc.DeleteRemoteWork(ctx, co, hrAcc, next.ID); !errors.Is(err, ErrRemoteActive) {
		t.Errorf("izin aktif tidak boleh dihapus, dapat %v", err)
	}
	if err := svc.DeleteRemoteWork(ctx, other, hrAcc, rw.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("perusahaan lain tidak boleh menghapus, dapat %v", err)
	}
	if err := svc.DeleteRemoteWork(ctx, co, hrAcc, rw.ID); err != nil { // sudah dicabut
		t.Errorf("hapus: %v", err)
	}
	run(func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO remote_work_requests (company_id, employee_id, kind, start_date, end_date, reason, status) VALUES
			($1,$2,'wfh','2020-02-01','2020-02-01','x','pending'), ($1,$2,'wfh','2020-03-01','2020-03-01','x','approved')`, co, emp2)
		return err
	})
	var ie *InputError
	if _, _, err := svc.PurgeRemoteWork(ctx, co, hrAcc, day(1)); !errors.As(err, &ie) {
		t.Errorf("tanggal besok harus ditolak, dapat %v", err)
	}
	if n, _, err := svc.PurgeRemoteWork(ctx, other, hrAcc, day(0)); err != nil || n != 0 {
		t.Errorf("perusahaan lain: %d %v", n, err)
	}
	if n, more, err := svc.PurgeRemoteWork(ctx, co, hrAcc, day(0)); err != nil || n != 121 || more {
		t.Errorf("hapus massal: %d %v %v", n, more, err) // 120 ditolak + 1 disetujui 2020
	}
	var left, steps int
	run(func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM remote_work_requests WHERE company_id=$1), (SELECT count(*) FROM approval_steps WHERE company_id=$1)`, co).Scan(&left, &steps)
	})
	if left != 4 || steps != 2 { // besok, hari ini, kemarin (shift malam), menunggu
		t.Errorf("sisa %d pengajuan, %d tahap", left, steps)
	}
	if items, _, err := svc.ListRemoteWork(ctx, other, RemoteFilter{}); err != nil || len(items) != 0 {
		t.Errorf("perusahaan lain harus kosong: %d %v", len(items), err)
	}
}
