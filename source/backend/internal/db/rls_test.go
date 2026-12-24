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
		if _, err := tx.Exec(ctx, `INSERT INTO attendance_breaks (company_id, employee_id, date, reason) VALUES ($1,$2,'2026-12-01','ibadah')`, coA, empID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO face_templates (company_id, employee_id, template, consent_at) VALUES ($1,$2,'\x00',now())`, coA, empID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO attendance_settings (company_id, face_required) VALUES ($1,true)`, coA); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO location_pings (company_id, employee_id, latitude, longitude) VALUES ($1,$2,-7.05,110.43)`, coA, empID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO attendance_corrections (company_id, employee_id, date, reason) VALUES ($1,$2,'2026-12-01','lupa')`, coA, empID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO remote_work_requests (company_id, employee_id, kind, start_date, end_date, reason) VALUES ($1,$2,'wfh','2026-12-01','2026-12-02','uji')`, coA, empID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO leave_types (company_id, code, name, annual_quota_days) VALUES ($1,'CT','Cuti Tahunan',12) RETURNING id`, coA).Scan(&leaveTypeID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO leave_requests (company_id, employee_id, leave_type_id, start_date, end_date, days, reason) VALUES ($1,$2,$3,'2026-12-10','2026-12-11',2,'keluarga')`, coA, empID, leaveTypeID); err != nil {
			return err
		}
		// 0039: penyesuaian saldo cuti.
		if _, err := tx.Exec(ctx, `INSERT INTO leave_balance_adjustments (company_id, employee_id, leave_type_id, year, kind, days, note) VALUES ($1,$2,$3,2026,'manual',2,'uji')`, coA, empID, leaveTypeID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO time_entries (company_id, employee_id, task) VALUES ($1,$2,'Rekap')`, coA, empID)
		return err
	})
	if err != nil {
		t.Fatalf("insert F1 rows: %v", err)
	}

	tables := []string{"employees", "employee_contracts", "attendance_locations", "holidays", "attendance_records", "attendance_breaks", "location_pings", "face_templates", "attendance_settings", "attendance_corrections", "remote_work_requests", "leave_types", "leave_requests", "leave_balance_adjustments", "time_entries"}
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

	var accX, accY uuid.UUID
	for _, dst := range []*uuid.UUID{&accX, &accY} {
		if err := owner.QueryRow(ctx, `INSERT INTO accounts (email, name) VALUES ($1, 'RLS Akun') RETURNING id`, uuid.NewString()+"@rls.test").Scan(dst); err != nil {
			t.Fatal(err)
		}
	}
	defer owner.Exec(ctx, `DELETE FROM accounts WHERE id IN ($1,$2)`, accX, accY)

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
		if _, err := tx.Exec(ctx, `INSERT INTO approval_flow_steps (company_id, request_type, step_no, approver_kind, approver_role) VALUES ($1,'leave',1,'role','admin_hr')`, coA); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO approval_steps (company_id, request_type, request_id, employee_id, step_no, approver_kind, approver_role) VALUES ($1,'leave',gen_random_uuid(),$2,1,'role','admin_hr')`, coA, empID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO approval_delegations (company_id, from_account_id, to_account_id, start_date, end_date) VALUES ($1,$2,$3,'2026-12-01','2026-12-31')`, coA, accX, accY); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO announcements (company_id, title, body) VALUES ($1,'Pengumuman A','isi')`, coA); err != nil {
			return err
		}
		// 0015: status cancelled diterima untuk pengajuan yang dibatalkan pengaju.
		if _, err := tx.Exec(ctx, `UPDATE overtime_requests SET status='cancelled' WHERE company_id=$1`, coA); err != nil {
			return err
		}
		// 0028: kas kecil.
		var pcAcctID uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO petty_cash_accounts (company_id, name, opening_balance) VALUES ($1,'Kas Kecil',500000) RETURNING id`, coA).Scan(&pcAcctID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO petty_cash_transactions (company_id, account_id, type, description, amount) VALUES ($1,$2,'expense','ATK',25000)`, coA, pcAcctID); err != nil {
			return err
		}
		// 0030: live tracking F4 (sesi selesai agar tidak bentrok indeks unik sesi aktif).
		var trackSessID uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO tracking_sessions (company_id, employee_id, status, end_at) VALUES ($1,$2,'ended',now()) RETURNING id`, coA, empID).Scan(&trackSessID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO tracking_points (company_id, session_id, employee_id, latitude, longitude, recorded_at) VALUES ($1,$2,$3,-7.05,110.43,now())`, coA, trackSessID, empID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO client_visits (company_id, employee_id, client_id, session_id, arrived_at) VALUES ($1,$2,$3,$4,now())`, coA, empID, clientID, trackSessID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO tracking_settings (company_id, incentive_per_km) VALUES ($1,500)`, coA); err != nil {
			return err
		}
		// 0032: inventaris aset.
		var assetID uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO assets (company_id, code, name, employee_id, assigned_at) VALUES ($1,'AST-001','Laptop',$2,now()) RETURNING id`, coA, empID).Scan(&assetID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO asset_assignments (company_id, asset_id, employee_id, note) VALUES ($1,$2,$3,'awal')`, coA, assetID, empID); err != nil {
			return err
		}
		// 0034: riwayat jabatan karyawan.
		if _, err := tx.Exec(ctx, `INSERT INTO employee_career_history (company_id, employee_id, change_type, effective_date) VALUES ($1,$2,'initial','2026-01-01')`, coA, empID); err != nil {
			return err
		}
		// 0035: KPI (indikator, penilaian, rincian).
		var kpiIndID, kpiEvalID uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO kpi_indicators (company_id, code, name, weight) VALUES ($1,'KPI-1','Ketepatan waktu',40) RETURNING id`, coA).Scan(&kpiIndID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO kpi_evaluations (company_id, employee_id, period, total_score, grade) VALUES ($1,$2,'2026-11',90,'A') RETURNING id`, coA, empID).Scan(&kpiEvalID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO kpi_evaluation_items (company_id, evaluation_id, indicator_id, indicator_name, weight, score) VALUES ($1,$2,$3,'Ketepatan waktu',40,90)`, coA, kpiEvalID, kpiIndID); err != nil {
			return err
		}
		// 0036: rekrutmen (lowongan + pelamar).
		var rctVacID uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO recruitment_vacancies (company_id, title, headcount) VALUES ($1,'Staff HR',1) RETURNING id`, coA).Scan(&rctVacID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO recruitment_applicants (company_id, vacancy_id, name, email) VALUES ($1,$2,'Rina','rina@contoh.id')`, coA, rctVacID); err != nil {
			return err
		}
		// 0042: tata letak slip gaji.
		if _, err := tx.Exec(ctx, `INSERT INTO payslip_settings (company_id, signer_name) VALUES ($1,'Dewi')`, coA); err != nil {
			return err
		}
		// 0044: honorarium bukan pegawai.
		if _, err := tx.Exec(ctx, `INSERT INTO honorarium_payments (company_id, payee_name, payee_nik, payment_date, description, gross, dpp, pph21, net, bp_no)
			VALUES ($1,'Tamu','3374000000000001','2026-03-10','Narasumber',1000000,500000,25000,975000,'BP21/2026/0001')`, coA); err != nil {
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
		"approval_flow_steps":        "company_id",
		"approval_steps":             "company_id",
		"approval_delegations":       "company_id",
		"announcements":              "company_id",
		"petty_cash_accounts":        "company_id",
		"petty_cash_transactions":    "company_id",
		"tracking_sessions":          "company_id",
		"tracking_points":            "company_id",
		"client_visits":              "company_id",
		"tracking_settings":          "company_id",
		"assets":                     "company_id",
		"asset_assignments":          "company_id",
		"employee_career_history":    "company_id",
		"kpi_indicators":             "company_id",
		"kpi_evaluations":            "company_id",
		"kpi_evaluation_items":       "company_id",
		"recruitment_vacancies":      "company_id",
		"recruitment_applicants":     "company_id",
		"payslip_settings":           "company_id",
		"honorarium_payments":        "company_id",
	}
	wantA := map[string]int{"payroll_components": 1, "employee_salary_components": 1, "payroll_runs": 2, "payroll_items": 1, "overtime_requests": 1, "cash_advances": 1, "ias_account_mappings": 1, "ias_credentials": 1, "reimbursements": 1, "clients": 1, "tasks": 1, "payroll_a1_slips": 1, "bpjs_settings": 1, "approval_flow_steps": 1, "approval_steps": 1, "approval_delegations": 1, "announcements": 1, "petty_cash_accounts": 1, "petty_cash_transactions": 1, "tracking_sessions": 1, "tracking_points": 1, "client_visits": 1, "tracking_settings": 1, "assets": 1, "asset_assignments": 1, "employee_career_history": 1, "kpi_indicators": 1, "kpi_evaluations": 1, "kpi_evaluation_items": 1, "recruitment_vacancies": 1, "recruitment_applicants": 1, "payslip_settings": 1, "honorarium_payments": 1}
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
