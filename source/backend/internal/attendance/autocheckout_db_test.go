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

// HR-ATT-07: presensi yang lupa pulang ditutup otomatis di akhir shift + grace, hanya bila diaktifkan.
func TestAutoCheckoutDB(t *testing.T) {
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

	var orgID, co, empID uuid.UUID
	if err := owner.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('Auto Org') RETURNING id`).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID)
	if err := owner.QueryRow(ctx, `INSERT INTO companies (organization_id, name) VALUES ($1,'Auto Co') RETURNING id`, orgID).Scan(&co); err != nil {
		t.Fatal(err)
	}
	if err := db.WithCompany(ctx, app, co, func(tx pgx.Tx) error {
		var shID uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO shifts (company_id, name, start_time, end_time, break_minutes) VALUES ($1,'Pagi','08:00','17:00',60) RETURNING id`, co).Scan(&shID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, name, shift_id, status) VALUES ($1,'A1','Lupa Pulang',$2,'active') RETURNING id`, co, shID).Scan(&empID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO tracking_sessions (company_id, employee_id, status, start_at) VALUES ($1,$2,'active','2026-12-18 01:00:00+00')`, co, empID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO attendance_records (company_id, employee_id, date, shift_id, check_in_at) VALUES ($1,$2,'2026-12-18',$3,'2026-12-18 01:00:00+00')`, co, empID, shID)
		return err
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	svc := New(app, org.New(app), employee.New(app))
	now := time.Date(2026, 12, 18, 12, 30, 0, 0, time.UTC) // 19:30 WIB, lewat akhir shift + 60 menit
	if n, err := svc.AutoCheckout(ctx, co, now); err != nil || n != 0 {
		t.Fatalf("nonaktif harus 0: n=%d err=%v", n, err)
	}
	if _, err := svc.SetSettings(ctx, co, uuid.Nil, Settings{FaceThreshold: 0.363, AutoCheckout: true, AutoCheckoutGraceMinutes: 60, MaxWorkHours: 12}); err != nil {
		t.Fatal(err)
	}
	if n, err := svc.AutoCheckout(ctx, co, time.Date(2026, 12, 18, 10, 30, 0, 0, time.UTC)); err != nil || n != 0 {
		t.Fatalf("sebelum grace harus 0: n=%d err=%v", n, err)
	}
	if n, err := svc.AutoCheckout(ctx, co, now); err != nil || n != 1 {
		t.Fatalf("harus menutup 1: n=%d err=%v", n, err)
	}
	var out time.Time
	var auto bool
	var work int
	if err := db.WithCompany(ctx, app, co, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT check_out_at, check_out_auto, work_minutes FROM attendance_records WHERE company_id=$1 AND employee_id=$2`, co, empID).Scan(&out, &auto, &work)
	}); err != nil {
		t.Fatal(err)
	}
	if !auto || !out.Equal(time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)) || work != 480 {
		t.Fatalf("hasil: out=%v auto=%v work=%d", out, auto, work)
	}
	var active int
	if err := db.WithCompany(ctx, app, co, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*) FROM tracking_sessions WHERE company_id=$1 AND status='active'`, co).Scan(&active)
	}); err != nil || active != 0 {
		t.Fatalf("sesi tracking harus diakhiri: active=%d err=%v", active, err)
	}
}
