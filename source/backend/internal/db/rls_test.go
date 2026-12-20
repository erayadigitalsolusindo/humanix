package db

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Butuh PostgreSQL nyata: TEST_DATABASE_URL (eraya_hr_app) dan TEST_DATABASE_OWNER_URL (pemilik).
// Tanpa itu tes di-skip; hasil skip bukan bukti RLS benar.
func TestRLSIsolation(t *testing.T) {
	appDSN, ownerDSN := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_DATABASE_OWNER_URL")
	if appDSN == "" || ownerDSN == "" {
		t.Skip("TEST_DATABASE_URL / TEST_DATABASE_OWNER_URL not set")
	}
	ctx := context.Background()
	if err := Migrate(ctx, ownerDSN); err != nil {
		t.Fatal(err)
	}
	owner, err := Connect(ctx, ownerDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	app, err := Connect(ctx, appDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()

	// Organisasi + dua perusahaan (tabel direktori, tanpa RLS) untuk menguji tabel bertenant branches.
	var orgID, coA, coB uuid.UUID
	if err := owner.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('RLS Test Org') RETURNING id`).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, orgID) //nolint:errcheck // bersih-bersih
	for _, dst := range []*uuid.UUID{&coA, &coB} {
		if err := owner.QueryRow(ctx, `INSERT INTO companies (organization_id, name) VALUES ($1, 'RLS Test Co') RETURNING id`, orgID).Scan(dst); err != nil {
			t.Fatal(err)
		}
	}

	insert := func(co uuid.UUID, code string) {
		t.Helper()
		err := WithCompany(ctx, app, co, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO branches (company_id, code, name) VALUES ($1, $2, $3)`, co, code, "Cabang "+code)
			return err
		})
		if err != nil {
			t.Fatalf("insert %s: %v", code, err)
		}
	}
	insert(coA, "A")
	insert(coB, "B")

	count := func(co uuid.UUID) int {
		t.Helper()
		var n int
		err := WithCompany(ctx, app, co, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT count(*) FROM branches WHERE company_id IN ($1, $2)`, coA, coB).Scan(&n)
		})
		if err != nil {
			t.Fatalf("count: %v", err)
		}
		return n
	}
	if got := count(coA); got != 1 {
		t.Fatalf("perusahaan A harus melihat 1 cabang, dapat %d", got)
	}
	if got := count(coB); got != 1 {
		t.Fatalf("perusahaan B harus melihat 1 cabang, dapat %d", got)
	}

	// Tanpa app.company_id, role non-owner tidak boleh melihat baris apa pun.
	var n int
	if err := app.QueryRow(ctx, `SELECT count(*) FROM branches WHERE company_id IN ($1, $2)`, coA, coB).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("tanpa tenant harus 0 baris, dapat %d", n)
	}

	// Menulis untuk tenant lain harus ditolak RLS.
	err = WithCompany(ctx, app, coA, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO branches (company_id, code, name) VALUES ($1, 'X', 'Silang')`, coB)
		return err
	})
	if err == nil {
		t.Fatal("insert lintas tenant harus ditolak RLS")
	}

	// activity_log append-only: role aplikasi tidak boleh UPDATE/DELETE.
	if _, err := app.Exec(ctx, `DELETE FROM activity_log WHERE company_id = $1`, coA); err == nil {
		t.Fatal("eraya_hr_app tidak boleh punya hak DELETE pada activity_log")
	}
	if _, err := app.Exec(ctx, `UPDATE activity_log SET action = 'x' WHERE company_id = $1`, coA); err == nil {
		t.Fatal("eraya_hr_app tidak boleh punya hak UPDATE pada activity_log")
	}
}

// TestRLSF1TenantIsolation memastikan tabel bertenant F1 (karyawan, absensi, cuti, tracker) terisolasi.
func TestRLSF1TenantIsolation(t *testing.T) {
	appDSN, ownerDSN := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_DATABASE_OWNER_URL")
	if appDSN == "" || ownerDSN == "" {
		t.Skip("TEST_DATABASE_URL / TEST_DATABASE_OWNER_URL not set")
	}
	ctx := context.Background()
	if err := Migrate(ctx, ownerDSN); err != nil {
		t.Fatal(err)
	}
	owner, err := Connect(ctx, ownerDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	app, err := Connect(ctx, appDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()

	var orgID, coA, coB uuid.UUID
	if err := owner.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('RLS F1 Org') RETURNING id`).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, orgID)
	for _, dst := range []*uuid.UUID{&coA, &coB} {
		if err := owner.QueryRow(ctx, `INSERT INTO companies (organization_id, name) VALUES ($1, 'RLS F1 Co') RETURNING id`, orgID).Scan(dst); err != nil {
			t.Fatal(err)
		}
	}

	var empID, leaveTypeID uuid.UUID
	err = WithCompany(ctx, app, coA, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, name, email) VALUES ($1,'E001','Karyawan A','a@contoh.id') RETURNING id`, coA).Scan(&empID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO employee_contracts (company_id, employee_id, contract_no, start_date) VALUES ($1,$2,'K-001','2026-01-01')`, coA, empID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO attendance_locations (company_id, name, latitude, longitude) VALUES ($1,'Kantor','-6.9','107.6')`, coA); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO holidays (company_id, date, name) VALUES ($1,'2026-08-17','HUT RI')`, coA); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO attendance_records (company_id, employee_id, date) VALUES ($1,$2,'2026-12-01')`, coA, empID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO attendance_corrections (company_id, employee_id, date, reason) VALUES ($1,$2,'2026-12-01','lupa')`, coA, empID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO leave_types (company_id, code, name, annual_quota_days) VALUES ($1,'CT','Cuti Tahunan',12) RETURNING id`, coA).Scan(&leaveTypeID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO leave_requests (company_id, employee_id, leave_type_id, start_date, end_date, days, reason) VALUES ($1,$2,$3,'2026-12-10','2026-12-11',2,'keluarga')`, coA, empID, leaveTypeID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO time_entries (company_id, employee_id, task) VALUES ($1,$2,'Rekap')`, coA, empID)
		return err
	})
	if err != nil {
		t.Fatalf("insert F1 rows: %v", err)
	}

	tables := []string{"employees", "employee_contracts", "attendance_locations", "holidays", "attendance_records", "attendance_corrections", "leave_types", "leave_requests", "time_entries"}
	count := func(co uuid.UUID) map[string]int {
		t.Helper()
		out := map[string]int{}
		for _, tbl := range tables {
			var n int
			err := WithCompany(ctx, app, co, func(tx pgx.Tx) error {
				return tx.QueryRow(ctx, `SELECT count(*) FROM `+tbl+` WHERE company_id IN ($1,$2)`, coA, coB).Scan(&n)
			})
			if err != nil {
				t.Fatalf("count %s: %v", tbl, err)
			}
			out[tbl] = n
		}
		return out
	}
	gotA, gotB := count(coA), count(coB)
	for _, tbl := range tables {
		if gotA[tbl] != 1 {
			t.Errorf("%s: perusahaan A harus melihat 1 baris, dapat %d", tbl, gotA[tbl])
		}
		if gotB[tbl] != 0 {
			t.Errorf("%s: perusahaan B harus melihat 0 baris, dapat %d", tbl, gotB[tbl])
		}
	}
	// Tanpa tenant: tidak boleh melihat baris apa pun.
	for _, tbl := range tables {
		var n int
		if err := app.QueryRow(ctx, `SELECT count(*) FROM `+tbl+` WHERE company_id IN ($1,$2)`, coA, coB).Scan(&n); err != nil {
			t.Fatalf("count tanpa tenant %s: %v", tbl, err)
		}
		if n != 0 {
			t.Errorf("%s: tanpa tenant harus 0 baris, dapat %d", tbl, n)
		}
	}
}

// TestRLSF2TenantIsolation memastikan tabel bertenant F2 (payroll) terisolasi antar perusahaan.
func TestRLSF2TenantIsolation(t *testing.T) {
	appDSN, ownerDSN := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_DATABASE_OWNER_URL")
	if appDSN == "" || ownerDSN == "" {
		t.Skip("TEST_DATABASE_URL / TEST_DATABASE_OWNER_URL not set")
	}
	ctx := context.Background()
	if err := Migrate(ctx, ownerDSN); err != nil {
		t.Fatal(err)
	}
	owner, err := Connect(ctx, ownerDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	app, err := Connect(ctx, appDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()

	var orgID, coA, coB uuid.UUID
	if err := owner.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('RLS F2 Org') RETURNING id`).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, orgID)
	for _, dst := range []*uuid.UUID{&coA, &coB} {
		if err := owner.QueryRow(ctx, `INSERT INTO companies (organization_id, name) VALUES ($1, 'RLS F2 Co') RETURNING id`, orgID).Scan(dst); err != nil {
			t.Fatal(err)
		}
	}

	err = WithCompany(ctx, app, coA, func(tx pgx.Tx) error {
		var empID, compID, runID, itemID, advID uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, name, email) VALUES ($1,'E001','Karyawan A','a@contoh.id') RETURNING id`, coA).Scan(&empID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO payroll_components (company_id, code, name, type) VALUES ($1,'GP','Gaji Pokok','earning') RETURNING id`, coA).Scan(&compID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO employee_salary_components (company_id, employee_id, component_id, amount) VALUES ($1,$2,$3,5000000)`, coA, empID, compID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO payroll_runs (company_id, period, run_no) VALUES ($1,'2026-11','RUN-001') RETURNING id`, coA).Scan(&runID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO payroll_items (company_id, run_id, employee_id, employee_name) VALUES ($1,$2,$3,'Karyawan A') RETURNING id`, coA, runID, empID).Scan(&itemID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO overtime_requests (company_id, employee_id, date, hours, reason) VALUES ($1,$2,'2026-11-10',2,'tutup buku')`, coA, empID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO cash_advances (company_id, employee_id, amount, monthly_deduction, remaining) VALUES ($1,$2,1000000,250000,1000000) RETURNING id`, coA, empID).Scan(&advID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO ias_account_mappings (company_id, key, account_code) VALUES ($1,'expense_salary','6101')`, coA); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO payroll_runs (company_id, period, run_no) VALUES ($1,'2026-12','RUN-002')`, coA); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO ias_credentials (company_id, base_url, key_id, secret_enc) VALUES ($1,'http://127.0.0.1:8083','sk_test',decode('00','hex'))`, coA); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO reimbursements (company_id, employee_id, category, expense_date, amount) VALUES ($1,$2,'transport','2026-11-05',50000)`, coA, empID); err != nil {
			return err
		}
		var clientID uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO clients (company_id, name) VALUES ($1,'PT Klien') RETURNING id`, coA).Scan(&clientID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO tasks (company_id, client_id, title) VALUES ($1,$2,'Instalasi')`, coA, clientID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO payroll_a1_slips (company_id, tax_year, employee_id, number) VALUES ($1,2026,$2,'A1/2026/001')`, coA, empID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO bpjs_settings (company_id, jkk_rate) VALUES ($1,0.54)`, coA); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatalf("insert F2 rows: %v", err)
	}

	// Tabel dengan kolom company_id (payroll_items tidak punya company_id? punya). Hitung baris per tabel.
	tables := map[string]string{
		"payroll_components":         "company_id",
		"employee_salary_components": "company_id",
		"payroll_runs":               "company_id",
		"payroll_items":              "company_id",
		"overtime_requests":          "company_id",
		"cash_advances":              "company_id",
		"ias_account_mappings":       "company_id",
		"ias_credentials":            "company_id",
		"reimbursements":             "company_id",
		"clients":                    "company_id",
		"tasks":                      "company_id",
		"payroll_a1_slips":           "company_id",
		"bpjs_settings":              "company_id",
	}
	wantA := map[string]int{"payroll_components": 1, "employee_salary_components": 1, "payroll_runs": 2, "payroll_items": 1, "overtime_requests": 1, "cash_advances": 1, "ias_account_mappings": 1, "ias_credentials": 1, "reimbursements": 1, "clients": 1, "tasks": 1, "payroll_a1_slips": 1, "bpjs_settings": 1}
	for tbl, col := range tables {
		count := func(co *uuid.UUID) int {
			var n int
			q := `SELECT count(*) FROM ` + tbl + ` WHERE ` + col + ` IN ($1,$2)`
			var err error
			if co == nil {
				err = app.QueryRow(ctx, q, coA, coB).Scan(&n)
			} else {
				err = WithCompany(ctx, app, *co, func(tx pgx.Tx) error {
					return tx.QueryRow(ctx, q, coA, coB).Scan(&n)
				})
			}
			if err != nil {
				t.Fatalf("count %s: %v", tbl, err)
			}
			return n
		}
		if got := count(&coA); got != wantA[tbl] {
			t.Errorf("%s: perusahaan A harus melihat %d baris, dapat %d", tbl, wantA[tbl], got)
		}
		if got := count(&coB); got != 0 {
			t.Errorf("%s: perusahaan B harus melihat 0 baris, dapat %d", tbl, got)
		}
		if got := count(nil); got != 0 {
			t.Errorf("%s: tanpa tenant harus 0 baris, dapat %d", tbl, got)
		}
	}
}
