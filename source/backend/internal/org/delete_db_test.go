package org

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"

	"eraya-hr/backend/internal/db"
)

func TestDeleteDB(t *testing.T) {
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

	ins := func(q string, args ...any) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		if err := owner.QueryRow(ctx, q+` RETURNING id`, args...).Scan(&id); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return id
	}
	orgID := ins(`INSERT INTO organizations (name) VALUES ('Del Org')`)
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID)
	co := ins(`INSERT INTO companies (organization_id, name) VALUES ($1,'Del Co')`, orgID)
	other := ins(`INSERT INTO companies (organization_id, name) VALUES ($1,'Del Lain')`, orgID)
	actor := ins(`INSERT INTO accounts (email, name) VALUES ($1,'Del')`, uuid.NewString()+"@contoh.id")
	defer owner.Exec(ctx, `DELETE FROM accounts WHERE id=$1`, actor)

	mk := map[string]func() uuid.UUID{
		"branches": func() uuid.UUID {
			return ins(`INSERT INTO branches (company_id, code, name) VALUES ($1,$2,'X')`, co, uuid.NewString())
		},
		"departments": func() uuid.UUID {
			return ins(`INSERT INTO departments (company_id, code, name) VALUES ($1,$2,'X')`, co, uuid.NewString())
		},
		"positions": func() uuid.UUID {
			return ins(`INSERT INTO positions (company_id, code, name) VALUES ($1,$2,'X')`, co, uuid.NewString())
		},
		"shifts": func() uuid.UUID {
			return ins(`INSERT INTO shifts (company_id, name, start_time, end_time) VALUES ($1,$2,'08:00','16:00')`, co, uuid.NewString())
		},
		"holidays": func() uuid.UUID {
			return ins(`INSERT INTO holidays (company_id, date, name) VALUES ($1,'2026-08-17','X')`, co)
		},
		"attendance_locations": func() uuid.UUID {
			return ins(`INSERT INTO attendance_locations (company_id, name, latitude, longitude, radius_m) VALUES ($1,'X',0,0,100)`, co)
		},
	}
	emp := ins(`INSERT INTO employees (company_id, employee_no, name, join_date) VALUES ($1,'D1','Del','2026-01-01')`, co)
	svc := New(app)

	// Setiap perujuk harus menahan penghapusan; setelah perujuk dilepas, data bisa dihapus.
	cases := []struct {
		d            deletable
		label        string
		use, release string // $1 = id data, $2 = perusahaan, $3 = karyawan
	}{
		{branchDel, "1 karyawan", `UPDATE employees SET branch_id=$1 WHERE company_id=$2 AND id=$3`, `UPDATE employees SET branch_id=NULL WHERE branch_id=$1 AND company_id=$2 AND id=$3`},
		{branchDel, "1 lokasi presensi", `INSERT INTO attendance_locations (branch_id, company_id, name, latitude, longitude, radius_m) SELECT $1,$2,'L',0,0,100 WHERE $3::uuid IS NOT NULL`, `DELETE FROM attendance_locations WHERE branch_id=$1 AND company_id=$2 AND $3::uuid IS NOT NULL`},
		{branchDel, "1 riwayat jabatan", `INSERT INTO employee_career_history (from_branch_id, company_id, employee_id, change_type, effective_date) VALUES ($1,$2,$3,'mutation','2026-01-01')`, `DELETE FROM employee_career_history WHERE from_branch_id=$1 AND company_id=$2 AND employee_id=$3`},
		{departmentDel, "1 karyawan", `UPDATE employees SET department_id=$1 WHERE company_id=$2 AND id=$3`, `UPDATE employees SET department_id=NULL WHERE department_id=$1 AND company_id=$2 AND id=$3`},
		{departmentDel, "1 sub-departemen", `INSERT INTO departments (parent_id, company_id, code, name) SELECT $1,$2,'SUB','S' WHERE $3::uuid IS NOT NULL`, `DELETE FROM departments WHERE parent_id=$1 AND company_id=$2 AND $3::uuid IS NOT NULL`},
		{departmentDel, "1 jabatan", `INSERT INTO positions (department_id, company_id, code, name) SELECT $1,$2,'P','P' WHERE $3::uuid IS NOT NULL`, `DELETE FROM positions WHERE department_id=$1 AND company_id=$2 AND $3::uuid IS NOT NULL`},
		{departmentDel, "1 tahap alur persetujuan", `INSERT INTO approval_flow_steps (department_id, company_id, request_type, step_no, approver_kind) SELECT $1,$2,'leave',1,'supervisor' WHERE $3::uuid IS NOT NULL`, `DELETE FROM approval_flow_steps WHERE department_id=$1 AND company_id=$2 AND $3::uuid IS NOT NULL`},
		{departmentDel, "1 lowongan", `INSERT INTO recruitment_vacancies (department_id, company_id, title) SELECT $1,$2,'V' WHERE $3::uuid IS NOT NULL`, `DELETE FROM recruitment_vacancies WHERE department_id=$1 AND company_id=$2 AND $3::uuid IS NOT NULL`},
		{departmentDel, "1 riwayat jabatan", `INSERT INTO employee_career_history (to_department_id, company_id, employee_id, change_type, effective_date) VALUES ($1,$2,$3,'initial','2026-01-01')`, `DELETE FROM employee_career_history WHERE to_department_id=$1 AND company_id=$2 AND employee_id=$3`},
		{positionDel, "1 karyawan", `UPDATE employees SET position_id=$1 WHERE company_id=$2 AND id=$3`, `UPDATE employees SET position_id=NULL WHERE position_id=$1 AND company_id=$2 AND id=$3`},
		{positionDel, "1 lowongan", `INSERT INTO recruitment_vacancies (position_id, company_id, title) SELECT $1,$2,'V' WHERE $3::uuid IS NOT NULL`, `DELETE FROM recruitment_vacancies WHERE position_id=$1 AND company_id=$2 AND $3::uuid IS NOT NULL`},
		{positionDel, "1 riwayat jabatan", `INSERT INTO employee_career_history (to_position_id, company_id, employee_id, change_type, effective_date) VALUES ($1,$2,$3,'initial','2026-01-01')`, `DELETE FROM employee_career_history WHERE to_position_id=$1 AND company_id=$2 AND employee_id=$3`},
		{shiftDel, "1 karyawan", `UPDATE employees SET shift_id=$1 WHERE company_id=$2 AND id=$3`, `UPDATE employees SET shift_id=NULL WHERE shift_id=$1 AND company_id=$2 AND id=$3`},
		{shiftDel, "1 catatan presensi", `INSERT INTO attendance_records (shift_id, company_id, employee_id, date) VALUES ($1,$2,$3,'2026-01-05')`, `DELETE FROM attendance_records WHERE shift_id=$1 AND company_id=$2 AND employee_id=$3`},
		{holidayDel, "1 payroll final di bulan itu", `INSERT INTO payroll_runs (company_id, period, run_no, status) SELECT $2,'2026-08','R1','finalized' WHERE $1::uuid IS NOT NULL AND $3::uuid IS NOT NULL`, `UPDATE payroll_runs SET status='cancelled' WHERE company_id=$2 AND $1::uuid IS NOT NULL AND $3::uuid IS NOT NULL`},
		{locationDel, "1 catatan presensi", `INSERT INTO attendance_records (check_out_location_id, company_id, employee_id, date) VALUES ($1,$2,$3,'2026-01-06')`, `DELETE FROM attendance_records WHERE check_out_location_id=$1 AND company_id=$2 AND employee_id=$3`},
	}
	// Nonaktif: ditolak selama ada karyawan aktif, boleh bila tinggal karyawan nonaktif, dan bisa diaktifkan lagi.
	shift := mk["shifts"]()
	setEmp := func(status string) {
		t.Helper()
		if _, err := owner.Exec(ctx, `UPDATE employees SET shift_id=$2, status=$3 WHERE id=$1`, emp, shift, status); err != nil {
			t.Fatal(err)
		}
	}
	isActive := func() (on bool) {
		t.Helper()
		if err := owner.QueryRow(ctx, `SELECT is_active FROM shifts WHERE id=$1`, shift).Scan(&on); err != nil {
			t.Fatal(err)
		}
		return
	}
	setEmp("active")
	var busy *InUseError
	if err := svc.SetActive(ctx, co, actor, shift, shiftDel, false); !errors.As(err, &busy) || !isActive() {
		t.Fatalf("nonaktifkan shift terpakai: err=%v", err)
	}
	if err := svc.SetActive(ctx, other, actor, shift, shiftDel, false); !errors.Is(err, ErrNotFound) {
		t.Fatalf("nonaktifkan dari perusahaan lain: err=%v", err)
	}
	setEmp("inactive")
	if err := svc.SetActive(ctx, co, actor, shift, shiftDel, false); err != nil || isActive() {
		t.Fatalf("nonaktifkan: err=%v", err)
	}
	if err := svc.SetActive(ctx, co, actor, shift, shiftDel, true); err != nil || !isActive() {
		t.Fatalf("aktifkan: err=%v", err)
	}
	for _, d := range []deletable{branchDel, departmentDel, positionDel, locationDel} {
		if err := svc.SetActive(ctx, co, actor, mk[d.table](), d, false); err != nil {
			t.Fatalf("nonaktifkan %s: %v", d.table, err)
		}
	}
	if _, err := owner.Exec(ctx, `UPDATE employees SET shift_id=NULL, status='active' WHERE id=$1`, emp); err != nil {
		t.Fatal(err)
	}

	for _, c := range cases {
		t.Run(c.d.table+"/"+c.label, func(t *testing.T) {
			id := mk[c.d.table]()
			if err := svc.Delete(ctx, other, actor, id, c.d); !errors.Is(err, ErrNotFound) {
				t.Fatalf("perusahaan lain: err=%v", err)
			}
			if _, err := owner.Exec(ctx, c.use, id, co, emp); err != nil {
				t.Fatal(err)
			}
			var used *InUseError
			if err := svc.Delete(ctx, co, actor, id, c.d); !errors.As(err, &used) || strings.Join(used.Usage, ",") != c.label {
				t.Fatalf("masih dipakai: err=%v", err)
			}
			if _, err := owner.Exec(ctx, c.release, id, co, emp); err != nil {
				t.Fatal(err)
			}
			if err := svc.Delete(ctx, co, actor, id, c.d); err != nil {
				t.Fatal(err)
			}
			if err := svc.Delete(ctx, co, actor, id, c.d); !errors.Is(err, ErrNotFound) {
				t.Fatalf("hapus ulang: err=%v", err)
			}
		})
	}
}
