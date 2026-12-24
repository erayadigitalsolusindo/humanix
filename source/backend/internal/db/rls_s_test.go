package db

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Uji RLS tabel fitur prioritas S (migrasi 0050+). Tiap entri: tabel + INSERT satu baris
// untuk perusahaan A ($1 = company_id, $2 = employee_id).
func TestRLSSTenantIsolation(t *testing.T) {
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

	var orgID, coA, coB, empID uuid.UUID
	if err := owner.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('RLS S Org') RETURNING id`).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, orgID) //nolint:errcheck // bersih-bersih
	for _, dst := range []*uuid.UUID{&coA, &coB} {
		if err := owner.QueryRow(ctx, `INSERT INTO companies (organization_id, name) VALUES ($1, 'RLS S Co') RETURNING id`, orgID).Scan(dst); err != nil {
			t.Fatal(err)
		}
	}

	// Akun direktori untuk FK account_id pada notifications.
	var notifAcc uuid.UUID
	if err := owner.QueryRow(ctx, `INSERT INTO accounts (email, name) VALUES ($1, 'RLS Notif') RETURNING id`, uuid.NewString()+"@rls.test").Scan(&notifAcc); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM accounts WHERE id=$1`, notifAcc) //nolint:errcheck // bersih-bersih

	rows := []struct{ table, insert string }{
		{"employee_documents", `INSERT INTO employee_documents (company_id, employee_id, doc_type, title, file_name, content) VALUES ($1,$2,'ktp','KTP','ktp.jpg','data:image/jpeg;base64,AA')`},
		{"employee_field_defs", `INSERT INTO employee_field_defs (company_id, key, label) SELECT $1,'gelar','Gelar' WHERE $2::uuid IS NOT NULL`},
		{"employee_field_values", `INSERT INTO employee_field_values (company_id, employee_id, field_id, value) VALUES ($1,$2,(SELECT id FROM employee_field_defs WHERE company_id=$1 LIMIT 1),'S.Kep')`},
		{"employee_family_members", `INSERT INTO employee_family_members (company_id, employee_id, name, relation) VALUES ($1,$2,'Ani','child')`},
		{"tax_withholders", `INSERT INTO tax_withholders (company_id, name, npwp) SELECT $1, 'Pemotong', '012345678901000' WHERE $2::uuid IS NOT NULL`},
		{"notifications", `INSERT INTO notifications (company_id, account_id, kind, title) SELECT $1,(SELECT id FROM accounts ORDER BY created_at LIMIT 1),'test','Tes' WHERE $2::uuid IS NOT NULL`},
		{"teams", `INSERT INTO teams (company_id, name, leader_id) VALUES ($1,'Ruang Melati',$2)`},
		{"asset_maintenance", `WITH a AS (INSERT INTO assets (company_id, code, name, employee_id) VALUES ($1,'AST-S','Aset',$2) RETURNING id)
			INSERT INTO asset_maintenance (company_id, asset_id, service_date, description) SELECT $1, id, '2026-12-01', 'Servis' FROM a`},
		{"team_members", `INSERT INTO team_members (company_id, team_id, employee_id) VALUES ($1,(SELECT id FROM teams WHERE company_id=$1 LIMIT 1),$2)`},
		{"payroll_extra_lines",`INSERT INTO payroll_extra_lines (company_id, run_id, employee_id, code, name, amount)
			VALUES ($1,(SELECT id FROM payroll_runs WHERE company_id=$1 AND run_type='extra' LIMIT 1),$2,'BONUS','Bonus',1000000)`},
	}
	err = WithCompany(ctx, app, coA, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, name) VALUES ($1,'S001','Karyawan S') RETURNING id`, coA).Scan(&empID); err != nil {
			return err
		}
		// 0054: dua run extra pada periode sama boleh (indeks unik parsial).
		for _, no := range []string{"EXT-001", "EXT-002"} {
			if _, err := tx.Exec(ctx, `INSERT INTO payroll_runs (company_id, period, run_type, run_no) VALUES ($1,'2026-12','extra',$2)`, coA, no); err != nil {
				return err
			}
		}
		for _, r := range rows {
			if _, err := tx.Exec(ctx, r.insert, coA, empID); err != nil {
				t.Errorf("insert %s: %v", r.table, err)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// Perusahaan B tidak boleh menyisipkan baris untuk perusahaan A.
	for _, r := range rows {
		err := WithCompany(ctx, app, coB, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, r.insert, coA, empID)
			return err
		})
		if err == nil {
			t.Errorf("%s: perusahaan B berhasil menyisipkan baris perusahaan A", r.table)
		}
	}
	for _, r := range rows {
		q := `SELECT count(*) FROM ` + r.table + ` WHERE company_id IN ($1,$2)`
		count := func(co *uuid.UUID) int {
			var n int
			var err error
			if co == nil {
				err = app.QueryRow(ctx, q, coA, coB).Scan(&n)
			} else {
				err = WithCompany(ctx, app, *co, func(tx pgx.Tx) error { return tx.QueryRow(ctx, q, coA, coB).Scan(&n) })
			}
			if err != nil {
				t.Fatalf("count %s: %v", r.table, err)
			}
			return n
		}
		if got := count(&coA); got != 1 {
			t.Errorf("%s: perusahaan A harus melihat 1 baris, dapat %d", r.table, got)
		}
		if got := count(&coB); got != 0 {
			t.Errorf("%s: perusahaan B harus melihat 0 baris, dapat %d", r.table, got)
		}
		if got := count(nil); got != 0 {
			t.Errorf("%s: tanpa tenant harus 0 baris, dapat %d", r.table, got)
		}
	}
}
