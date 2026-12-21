package employee

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/crypto"
)

func isInputErr(err error) bool {
	var ie *InputError
	return errors.As(err, &ie)
}

// Riwayat jabatan, mutasi, dan promosi (HR-EMP-06): riwayat awal, ubah penempatan, validasi, dan HTTP.
func TestCareerDB(t *testing.T) {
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
	if err := owner.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('Career Org') RETURNING id`).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID)
	if err := owner.QueryRow(ctx, `INSERT INTO companies (organization_id, name) VALUES ($1,'Career Co') RETURNING id`, orgID).Scan(&co); err != nil {
		t.Fatal(err)
	}

	hash, err := crypto.HashPassword("Rahasia123!")
	if err != nil {
		t.Fatal(err)
	}
	var adminAcc uuid.UUID
	if err := owner.QueryRow(ctx, `INSERT INTO accounts (email, name, password_hash) VALUES ($1,'Admin Karir',$2) RETURNING id`,
		uuid.NewString()+"@career.test", hash).Scan(&adminAcc); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { owner.Exec(ctx, `DELETE FROM accounts WHERE id=$1`, adminAcc) })

	var branchA, branchB, deptA, deptB, posA, posB, posC, supID uuid.UUID
	if err := db.WithCompany(ctx, app, co, func(tx pgx.Tx) error {
		var roleID uuid.UUID
		if err := tx.QueryRow(ctx, `WITH r AS (INSERT INTO roles (company_id, name, is_system) VALUES ($1,'admin_hr',true) RETURNING id), w AS (INSERT INTO role_permissions (role_id, company_id, module, action) SELECT id, $1, 'web', 'view' FROM r) SELECT id FROM r`, co).Scan(&roleID); err != nil {
			return err
		}
		for _, a := range []string{"view", "create", "edit", "delete", "approve"} {
			if _, err := tx.Exec(ctx, `INSERT INTO role_permissions (role_id, company_id, module, action) VALUES ($1,$2,'employees',$3)`, roleID, co, a); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id) VALUES ($1,$2,$3)`, co, adminAcc, roleID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO branches (company_id, code, name) VALUES ($1,'A','Cabang A') RETURNING id`, co).Scan(&branchA); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO branches (company_id, code, name) VALUES ($1,'B','Cabang B') RETURNING id`, co).Scan(&branchB); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO departments (company_id, code, name) VALUES ($1,'DA','Dept A') RETURNING id`, co).Scan(&deptA); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO departments (company_id, code, name) VALUES ($1,'DB','Dept B') RETURNING id`, co).Scan(&deptB); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO positions (company_id, code, name) VALUES ($1,'PA','Staf') RETURNING id`, co).Scan(&posA); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO positions (company_id, code, name) VALUES ($1,'PB','Supervisor') RETURNING id`, co).Scan(&posB); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO positions (company_id, code, name) VALUES ($1,'PC','Manajer') RETURNING id`, co).Scan(&posC); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, name, status) VALUES ($1,'S001','Atasan Langsung','active') RETURNING id`, co).Scan(&supID)
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	svc := New(app)
	emp, err := svc.Create(ctx, co, adminAcc, EmployeeInput{
		EmployeeNo: "C001", Name: "Budi Karier", JoinDate: "2026-01-10",
		BranchID: &branchA, DepartmentID: &deptA, PositionID: &posA, SupervisorID: &supID,
	})
	if err != nil {
		t.Fatalf("buat karyawan: %v", err)
	}

	hist, err := svc.ListCareer(ctx, co, emp.ID)
	if err != nil || len(hist) != 1 {
		t.Fatalf("riwayat awal salah: %+v err=%v", hist, err)
	}
	init := hist[0]
	if init.ChangeType != "initial" || init.EffectiveDate != "2026-01-10" || init.FromPositionID != nil ||
		init.ToPositionName != "Staf" || init.ToDepartmentName != "Dept A" || init.ToBranchName != "Cabang A" ||
		init.ToSupervisorName != "Atasan Langsung" {
		t.Fatalf("riwayat awal salah: %+v", init)
	}

	// Promosi: jabatan Staf → Supervisor, penempatan lain tetap.
	promo, err := svc.CreateCareer(ctx, co, adminAcc, emp.ID, CareerInput{
		ChangeType: "promotion", EffectiveDate: "2026-03-01", PositionID: &posB, Note: "Naik jabatan",
	})
	if err != nil {
		t.Fatalf("promosi: %v", err)
	}
	if promo.ChangeType != "promotion" || promo.FromPositionName != "Staf" || promo.ToPositionName != "Supervisor" ||
		promo.FromDepartmentName != "Dept A" || promo.ToDepartmentName != "Dept A" ||
		promo.FromBranchName != "Cabang A" || promo.ToBranchName != "Cabang A" || promo.Note != "Naik jabatan" {
		t.Fatalf("catatan promosi salah: %+v", promo)
	}
	if e, err := svc.Get(ctx, co, emp.ID); err != nil || e.PositionID == nil || *e.PositionID != posB || e.PositionName != "Supervisor" {
		t.Fatalf("penempatan setelah promosi salah: %+v err=%v", e, err)
	}

	// Mutasi: pindah cabang, departemen, dan jabatan sekaligus.
	mut, err := svc.CreateCareer(ctx, co, adminAcc, emp.ID, CareerInput{
		ChangeType: "mutation", EffectiveDate: "2026-04-01", BranchID: &branchB, DepartmentID: &deptB, PositionID: &posC,
	})
	if err != nil {
		t.Fatalf("mutasi: %v", err)
	}
	if mut.FromBranchName != "Cabang A" || mut.ToBranchName != "Cabang B" || mut.FromDepartmentName != "Dept A" ||
		mut.ToDepartmentName != "Dept B" || mut.FromPositionName != "Supervisor" || mut.ToPositionName != "Manajer" {
		t.Fatalf("catatan mutasi salah: %+v", mut)
	}
	if e, err := svc.Get(ctx, co, emp.ID); err != nil || *e.BranchID != branchB || *e.DepartmentID != deptB || *e.PositionID != posC || *e.SupervisorID != supID {
		t.Fatalf("penempatan setelah mutasi salah: %+v err=%v", e, err)
	}

	hist, err = svc.ListCareer(ctx, co, emp.ID)
	if err != nil || len(hist) != 3 || hist[0].ChangeType != "mutation" || hist[1].ChangeType != "promotion" || hist[2].ChangeType != "initial" {
		t.Fatalf("urutan riwayat salah: %+v err=%v", hist, err)
	}

	// Validasi.
	future := time.Now().In(time.FixedZone("WIB", 7*3600)).AddDate(0, 0, 2).Format("2006-01-02")
	cases := []struct {
		name string
		in   CareerInput
	}{
		{"tanpa perubahan", CareerInput{ChangeType: "mutation", EffectiveDate: "2026-05-01"}},
		{"nilai sama", CareerInput{ChangeType: "mutation", EffectiveDate: "2026-05-01", PositionID: &posC}},
		{"tipe salah", CareerInput{ChangeType: "naik", EffectiveDate: "2026-05-01", PositionID: &posA}},
		{"tanggal masa depan", CareerInput{ChangeType: "promotion", EffectiveDate: future, PositionID: &posA}},
		{"tanggal salah", CareerInput{ChangeType: "promotion", EffectiveDate: "2026-13-01", PositionID: &posA}},
		{"jabatan tak dikenal", CareerInput{ChangeType: "promotion", EffectiveDate: "2026-05-01", PositionID: ptrUUID(uuid.New())}},
		{"atasan diri sendiri", CareerInput{ChangeType: "mutation", EffectiveDate: "2026-05-01", SupervisorID: &emp.ID}},
	}
	for _, tc := range cases {
		if _, err := svc.CreateCareer(ctx, co, adminAcc, emp.ID, tc.in); !isInputErr(err) {
			t.Errorf("%s: harus InputError, dapat %v", tc.name, err)
		}
	}
	if _, err := svc.ListCareer(ctx, co, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("riwayat karyawan tak dikenal harus ErrNotFound, dapat %v", err)
	}
	if _, err := svc.CreateCareer(ctx, co, adminAcc, uuid.New(), CareerInput{ChangeType: "promotion", EffectiveDate: "2026-05-01", PositionID: &posA}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("mutasi karyawan tak dikenal harus ErrNotFound, dapat %v", err)
	}
	if err := svc.Deactivate(ctx, co, adminAcc, emp.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateCareer(ctx, co, adminAcc, emp.ID, CareerInput{ChangeType: "promotion", EffectiveDate: "2026-05-01", PositionID: &posA}); !errors.Is(err, ErrInactive) {
		t.Fatalf("karyawan nonaktif harus ErrInactive, dapat %v", err)
	}

	// Aktifkan kembali agar bisa diuji lewat HTTP.
	if err := db.WithCompany(ctx, app, co, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE employees SET status='active' WHERE company_id=$1 AND id=$2`, co, emp.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	// HTTP: daftar dan catat riwayat.
	authSvc := auth.New(app, []byte("0123456789abcdef0123456789abcdef"), time.Hour, 24*time.Hour)
	router := chi.NewRouter()
	NewHandler(svc, authSvc).Routes(router)
	var email string
	if err := owner.QueryRow(ctx, `SELECT email FROM accounts WHERE id=$1`, adminAcc).Scan(&email); err != nil {
		t.Fatal(err)
	}
	login, err := authSvc.Login(ctx, email, "Rahasia123!")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	call := func(method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+login.AccessToken)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	if rec := call(http.MethodGet, "/api/v1/employees/"+emp.ID.String()+"/career", ""); rec.Code != http.StatusOK {
		t.Fatalf("GET riwayat = %d: %s", rec.Code, rec.Body.String())
	}
	rec := call(http.MethodPost, "/api/v1/employees/"+emp.ID.String()+"/career",
		`{"change_type":"promotion","effective_date":"2026-06-01","position_id":"`+posB.String()+`","note":"kembali"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST riwayat = %d: %s", rec.Code, rec.Body.String())
	}
	var created CareerRecord
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || created.ToPositionName != "Supervisor" || created.FromPositionName != "Manajer" {
		t.Fatalf("respons riwayat salah: %s err=%v", rec.Body.String(), err)
	}
	if err := db.WithCompany(ctx, app, co, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE employees SET status='inactive' WHERE company_id=$1 AND id=$2`, co, emp.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if rec := call(http.MethodPost, "/api/v1/employees/"+emp.ID.String()+"/career",
		`{"change_type":"promotion","effective_date":"2026-06-02","position_id":"`+posA.String()+`"}`); rec.Code != http.StatusConflict {
		t.Fatalf("POST riwayat karyawan nonaktif = %d: %s", rec.Code, rec.Body.String())
	}
}

func ptrUUID(id uuid.UUID) *uuid.UUID { return &id }
