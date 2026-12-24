package org

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"

	"eraya-hr/backend/internal/db"
)

func TestUpdateDB(t *testing.T) {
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
	ins := func(q string, args ...any) (id uuid.UUID) {
		t.Helper()
		if err := owner.QueryRow(ctx, q+` RETURNING id`, args...).Scan(&id); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return
	}
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	orgID := ins(`INSERT INTO organizations (name) VALUES ('Upd Org')`)
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID)
	co := ins(`INSERT INTO companies (organization_id, name) VALUES ($1,'Upd Co')`, orgID)
	other := ins(`INSERT INTO companies (organization_id, name) VALUES ($1,'Upd Lain')`, orgID)
	actor := ins(`INSERT INTO accounts (email, name) VALUES ($1,'Upd')`, uuid.NewString()+"@contoh.id")
	defer owner.Exec(ctx, `DELETE FROM accounts WHERE id=$1`, actor)
	svc := New(app)
	on, off := true, false
	var bad *InputError
	var used *InUseError

	// Departemen: pindah induk, tanpa lingkaran, tanpa lintas perusahaan.
	a, err := svc.CreateDepartment(ctx, co, actor, DepartmentInput{Code: "A", Name: "A"})
	ok(err)
	b, err := svc.CreateDepartment(ctx, co, actor, DepartmentInput{Code: "B", Name: "B"})
	ok(err)
	c, err := svc.CreateDepartment(ctx, co, actor, DepartmentInput{Code: "C", Name: "C", ParentID: &b.ID})
	ok(err)
	foreign, err := svc.CreateDepartment(ctx, other, actor, DepartmentInput{Code: "F", Name: "F"})
	ok(err)
	ok(svc.UpdateDepartment(ctx, co, actor, b.ID, DepartmentInput{Code: "B2", Name: "B baru", ParentID: &a.ID}))
	for _, parent := range []uuid.UUID{a.ID, b.ID, c.ID} {
		if err := svc.UpdateDepartment(ctx, co, actor, a.ID, DepartmentInput{Code: "A", Name: "A", ParentID: &parent}); !errors.As(err, &bad) {
			t.Fatalf("induk melingkar: err=%v", err)
		}
	}
	if err := svc.UpdateDepartment(ctx, co, actor, a.ID, DepartmentInput{Code: "A", Name: "A", ParentID: &foreign.ID}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("induk perusahaan lain: err=%v", err)
	}
	if err := svc.UpdateDepartment(ctx, other, actor, a.ID, DepartmentInput{Code: "A", Name: "X"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ubah dari perusahaan lain: err=%v", err)
	}
	if err := svc.UpdateDepartment(ctx, co, actor, a.ID, DepartmentInput{Code: "b2", Name: "A"}); !errors.Is(err, ErrConflict) {
		t.Fatalf("kode ganda: err=%v", err)
	}
	// Nonaktif ditolak = isian lain ikut batal.
	if err := svc.UpdateDepartment(ctx, co, actor, a.ID, DepartmentInput{Code: "A", Name: "Batal", IsActive: &off}); !errors.As(err, &used) {
		t.Fatalf("nonaktif masih dipakai: err=%v", err)
	}
	ok(svc.UpdateDepartment(ctx, co, actor, c.ID, DepartmentInput{Code: "C", Name: "C", ParentID: &b.ID, IsActive: &off}))
	list, err := svc.ListDepartments(ctx, co)
	ok(err)
	for _, d := range list {
		switch d.ID {
		case a.ID:
			if d.Name != "A" || !d.IsActive {
				t.Fatalf("A berubah: %+v", d)
			}
		case b.ID:
			if d.Code != "B2" || d.Name != "B baru" || d.ParentID == nil || *d.ParentID != a.ID || !d.IsActive {
				t.Fatalf("B: %+v", d)
			}
		case c.ID:
			if d.IsActive {
				t.Fatalf("C masih aktif: %+v", d)
			}
		}
	}

	br, err := svc.CreateBranch(ctx, co, actor, BranchInput{Code: "P", Name: "Pusat"})
	ok(err)
	ok(svc.UpdateBranch(ctx, co, actor, br.ID, BranchInput{Code: "P1", Name: "Pusat 1", IsActive: &off}))
	ps, err := svc.CreatePosition(ctx, co, actor, PositionInput{Code: "S", Name: "Staf"})
	ok(err)
	ok(svc.UpdatePosition(ctx, co, actor, ps.ID, PositionInput{Code: "S", Name: "Staf 1", DepartmentID: &a.ID}))
	if err := svc.UpdatePosition(ctx, co, actor, ps.ID, PositionInput{Code: "S", Name: "S", DepartmentID: &foreign.ID}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("departemen perusahaan lain: err=%v", err)
	}
	// Jenjang jabatan: satu departemen, tanpa lingkaran, dan bawahan menahan pindah/nonaktif/hapus atasannya.
	sub, err := svc.CreatePosition(ctx, co, actor, PositionInput{Code: "S2", Name: "Staf 2", DepartmentID: &a.ID, ParentID: &ps.ID})
	ok(err)
	if sub.ParentID == nil || *sub.ParentID != ps.ID {
		t.Fatalf("atasan jabatan: %+v", sub)
	}
	if _, err := svc.CreatePosition(ctx, co, actor, PositionInput{Code: "S3", Name: "S", DepartmentID: &b.ID, ParentID: &ps.ID}); !errors.As(err, &bad) {
		t.Fatalf("atasan beda departemen: err=%v", err)
	}
	for _, parent := range []uuid.UUID{ps.ID, sub.ID} {
		if err := svc.UpdatePosition(ctx, co, actor, ps.ID, PositionInput{Code: "S", Name: "S", DepartmentID: &a.ID, ParentID: &parent}); !errors.As(err, &bad) {
			t.Fatalf("jabatan melingkar: err=%v", err)
		}
	}
	if err := svc.UpdatePosition(ctx, co, actor, ps.ID, PositionInput{Code: "S", Name: "S", DepartmentID: &b.ID}); !errors.As(err, &used) {
		t.Fatalf("pindah departemen dengan bawahan: err=%v", err)
	}
	if err := svc.UpdatePosition(ctx, co, actor, ps.ID, PositionInput{Code: "S", Name: "S", DepartmentID: &a.ID, IsActive: &off}); !errors.As(err, &used) {
		t.Fatalf("nonaktif dengan bawahan aktif: err=%v", err)
	}
	if err := svc.Delete(ctx, co, actor, ps.ID, positionDel); !errors.As(err, &used) {
		t.Fatalf("hapus dengan bawahan: err=%v", err)
	}
	ok(svc.UpdatePosition(ctx, co, actor, sub.ID, PositionInput{Code: "S2", Name: "Staf 2", DepartmentID: &b.ID}))
	ok(svc.Delete(ctx, co, actor, ps.ID, positionDel))
	sh, err := svc.CreateShift(ctx, co, actor, ShiftInput{Name: "Pagi", StartTime: "08:00", EndTime: "16:00"})
	ok(err)
	ok(svc.UpdateShift(ctx, co, actor, sh.ID, ShiftInput{Name: "Malam", StartTime: "22:00", EndTime: "06:00", BreakMinutes: 30, WorkDays: []int{7, 1}, IsActive: &on}))
	if sh, err = svc.ShiftByID(ctx, co, sh.ID); err != nil || sh.Name != "Malam" || sh.StartTime != "22:00" || !sh.CrossesMidnight || sh.BreakMinutes != 30 || len(sh.WorkDays) != 2 || sh.WorkDays[0] != 1 {
		t.Fatalf("shift: %+v err=%v", sh, err)
	}
	loc, err := svc.CreateLocation(ctx, co, actor, LocationInput{Name: "Kantor", Latitude: -7, Longitude: 110})
	ok(err)
	_, err = svc.SetLocationIPs(ctx, co, actor, loc.ID, []string{"10.0.0.1"})
	ok(err)
	ok(svc.UpdateLocation(ctx, co, actor, loc.ID, LocationInput{Name: "Kantor 2", Latitude: -7.1, Longitude: 110.1, RadiusM: 50}))
	if locs, err := svc.ActiveLocations(ctx, co); err != nil || len(locs) != 1 || locs[0].Name != "Kantor 2" || locs[0].RadiusM != 50 || len(locs[0].AllowedIPs) != 1 {
		t.Fatalf("lokasi: %+v err=%v", locs, err)
	}

	// Hari libur: bulan yang gajinya final tidak boleh berubah, baik asal maupun tujuan; ganti nama tetap boleh.
	ins(`INSERT INTO payroll_runs (company_id, period, run_no, status) VALUES ($1,'2026-08','R1','finalized')`, co)
	aug := ins(`INSERT INTO holidays (company_id, date, name) VALUES ($1,'2026-08-17','X')`, co)
	sep, err := svc.CreateHoliday(ctx, co, actor, HolidayInput{Date: "2026-09-01", Name: "S"})
	ok(err)
	ok(svc.UpdateHoliday(ctx, co, actor, aug, HolidayInput{Date: "2026-08-17", Name: "Kemerdekaan"}))
	if err := svc.UpdateHoliday(ctx, co, actor, aug, HolidayInput{Date: "2026-10-01", Name: "X"}); !errors.As(err, &used) {
		t.Fatalf("pindah dari bulan final: err=%v", err)
	}
	if err := svc.UpdateHoliday(ctx, co, actor, sep.ID, HolidayInput{Date: "2026-08-18", Name: "X"}); !errors.As(err, &used) {
		t.Fatalf("pindah ke bulan final: err=%v", err)
	}
	ok(svc.UpdateHoliday(ctx, co, actor, sep.ID, HolidayInput{Date: "2026-09-02", Name: "S"}))
}
