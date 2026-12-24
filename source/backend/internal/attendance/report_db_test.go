package attendance

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/employee"
	"eraya-hr/backend/internal/org"
)

func TestDayStatus(t *testing.T) {
	const y, today, z = "2026-12-10", "2026-12-11", "2026-12-12"
	for _, c := range []struct {
		in, late, holiday, workday, leave bool
		date, want                        string
	}{
		{true, false, false, true, false, y, "present"},
		{true, true, false, true, false, y, "late"},
		{true, false, true, true, false, y, "present"}, // masuk di hari libur tetap hadir
		{false, false, true, true, true, y, "holiday"},
		{false, false, false, false, true, y, "off"},
		{false, false, false, true, true, y, "leave"},
		{false, false, false, true, true, z, "leave"},
		{false, false, false, true, false, y, "absent"},
		{false, false, false, true, false, today, "waiting"},
		{false, false, false, true, false, z, "upcoming"},
	} {
		if got := dayStatus(c.in, c.late, c.holiday, c.workday, c.leave, c.date, today); got != c.want {
			t.Errorf("%+v = %s", c, got)
		}
	}
}

// Laporan bulanan: status tiap hari, total, masa kerja, dan isolasi perusahaan.
func TestReportDB(t *testing.T) {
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

	var orgID, co, other uuid.UUID
	if err := owner.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('Report Org') RETURNING id`).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID)
	for _, dst := range []*uuid.UUID{&co, &other} {
		if err := owner.QueryRow(ctx, `INSERT INTO companies (organization_id, name) VALUES ($1,'Report Co') RETURNING id`, orgID).Scan(dst); err != nil {
			t.Fatal(err)
		}
	}
	// Juni 2026: 1 = Senin. A masuk 1 (tepat) & 2 (telat), cuti 3–4 (4 juga libur), izin datang terlambat 5 tanpa hadir = alpa.
	if err := db.WithCompany(ctx, app, co, func(tx pgx.Tx) error {
		var a, b, lt uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, name, join_date) VALUES ($1,'01','Ani','2026-01-01') RETURNING id`, co).Scan(&a); err != nil {
			return err
		}
		// Keluar 2 Juni: hari sesudahnya tidak dihitung.
		if err := tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, name, join_date, end_date, status) VALUES ($1,'02','Budi','2026-01-01','2026-06-02','inactive') RETURNING id`, co).Scan(&b); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO employees (company_id, employee_no, name, join_date) VALUES ($1,'03','Belum Masuk','2026-07-01')`, co); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO leave_types (company_id, code, name) VALUES ($1,'CT','Cuti Tahunan') RETURNING id`, co).Scan(&lt); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO holidays (company_id, date, name) VALUES ($1,'2026-06-04','Libur Uji')`, co); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO leave_requests (company_id, employee_id, leave_type_id, start_date, end_date, days, reason, status, duration, permit_time) VALUES
			($1,$2,$3,'2026-06-03','2026-06-04',2,'x','approved','full',NULL), ($1,$2,$3,'2026-06-05','2026-06-05',1,'x','approved','late_arrival','10:00'),
			($1,$2,$3,'2026-06-08','2026-06-08',1,'x','pending','full',NULL)`, co, a, lt); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO attendance_breaks (company_id, employee_id, date, reason, started_at, ended_at) VALUES
			($1,$2,'2026-06-01','makan','2026-06-01 05:00+00','2026-06-01 05:30+00'), ($1,$2,'2026-06-01','ibadah','2026-06-01 08:00+00','2026-06-01 08:10+00'),
			($1,$2,'2026-06-02','pribadi','2026-06-02 03:00+00',NULL)`, co, a); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO attendance_records (company_id, employee_id, date, check_in_at, check_out_at, late_minutes, work_minutes) VALUES
			($1,$2,'2026-06-01','2026-06-01 01:00+00','2026-06-01 09:00+00',0,480), ($1,$2,'2026-06-02','2026-06-02 01:30+00',NULL,30,0)`, co, a)
		return err
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	svc := New(app, org.New(app), employee.New(app))
	from, to := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 6, 8, 0, 0, 0, 0, time.UTC)
	rep, err := svc.Report(ctx, co, from, to, nil)
	if err != nil || len(rep.Employees) != 2 || rep.Holidays["2026-06-04"] != "Libur Uji" {
		t.Fatalf("laporan: %+v err=%v", rep, err)
	}
	a, b := rep.Employees[0], rep.Employees[1]
	want := []string{"present", "late", "leave", "holiday", "absent", "off", "off", "absent"}
	for i, d := range a.Days {
		if d.Status != want[i] {
			t.Errorf("%s = %s, mau %s", d.Date, d.Status, want[i])
		}
	}
	if a.Totals != (ReportTotals{Present: 2, Late: 1, LateMinutes: 30, Leave: 1, Absent: 2, WorkMinutes: 480}) {
		t.Errorf("total Ani: %+v", a.Totals)
	}
	if a.Days[1].CheckOutAt != nil || a.Days[4].Leave != "Cuti Tahunan" {
		t.Errorf("rincian hari salah: %+v", a.Days)
	}
	if br := a.Days[0].Breaks; len(br) != 2 || br[0].Reason != "makan" || br[1].EndedAt == nil {
		t.Errorf("istirahat 1 Juni: %+v", br)
	}
	if br := a.Days[1].Breaks; len(br) != 1 || br[0].EndedAt != nil || len(b.Days[0].Breaks) != 0 {
		t.Errorf("istirahat terbuka 2 Juni: %+v", br)
	}
	if len(b.Days) != 2 || b.Totals.Absent != 2 {
		t.Errorf("Budi: %+v", b)
	}
	header, rows := reportTable(rep, from, to)
	if len(header) != 3+8+7 || len(rows[0]) != len(header) || len(rows[1]) != len(header) || rows[0][4] != "T" || rows[1][5] != "" || rows[0][len(header)-1] != "8.00" {
		t.Errorf("ekspor: %v %v", header, rows)
	}
	if rep, err := svc.Report(ctx, other, from, to, nil); err != nil || len(rep.Employees) != 0 {
		t.Errorf("perusahaan lain harus kosong: %+v err=%v", rep.Employees, err)
	}
}
