package recruitment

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
	"eraya-hr/backend/internal/employee"
	"eraya-hr/backend/internal/platform/crypto"
)

func isInputErr(err error) bool {
	var ie *InputError
	return errors.As(err, &ie)
}

// Rekrutmen: lowongan, pelamar, tahapan seleksi, dan penerimaan jadi karyawan.
func TestRecruitmentDB(t *testing.T) {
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
	if err := owner.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('RCT Org') RETURNING id`).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID)
	if err := owner.QueryRow(ctx, `INSERT INTO companies (organization_id, name) VALUES ($1,'RCT Co') RETURNING id`, orgID).Scan(&co); err != nil {
		t.Fatal(err)
	}
	hash, err := crypto.HashPassword("Rahasia123!")
	if err != nil {
		t.Fatal(err)
	}
	var adminAcc uuid.UUID
	if err := owner.QueryRow(ctx, `INSERT INTO accounts (email, name, password_hash) VALUES ($1,'Admin RCT',$2) RETURNING id`,
		uuid.NewString()+"@rct.test", hash).Scan(&adminAcc); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { owner.Exec(ctx, `DELETE FROM accounts WHERE id=$1`, adminAcc) })

	var deptID uuid.UUID
	if err := db.WithCompany(ctx, app, co, func(tx pgx.Tx) error {
		var roleID uuid.UUID
		if err := tx.QueryRow(ctx, `WITH r AS (INSERT INTO roles (company_id, name, is_system) VALUES ($1,'admin_hr',true) RETURNING id), w AS (INSERT INTO role_permissions (role_id, company_id, module, action) SELECT id, $1, 'web', 'view' FROM r) SELECT id FROM r`, co).Scan(&roleID); err != nil {
			return err
		}
		for _, a := range []string{"view", "create", "edit", "delete", "approve"} {
			if _, err := tx.Exec(ctx, `INSERT INTO role_permissions (role_id, company_id, module, action) VALUES ($1,$2,'recruitment',$3)`, roleID, co, a); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id) VALUES ($1,$2,$3)`, co, adminAcc, roleID); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO departments (company_id, code, name) VALUES ($1,'HRD','HRD') RETURNING id`, co).Scan(&deptID)
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	empSvc := employee.New(app)
	svc := New(app, empSvc)

	v, err := svc.CreateVacancy(ctx, co, adminAcc, VacancyInput{Title: " Staff HR ", DepartmentID: &deptID, Headcount: 2})
	if err != nil || v.Title != "Staff HR" || v.Status != "open" || v.Headcount != 2 || v.DepartmentName != "HRD" || v.ApplicantCount != 0 || v.OpenedAt == "" {
		t.Fatalf("buat lowongan salah: %+v err=%v", v, err)
	}
	if _, err := svc.CreateVacancy(ctx, co, adminAcc, VacancyInput{Title: "", Headcount: 1}); !isInputErr(err) {
		t.Fatalf("judul kosong harus InputError, dapat %v", err)
	}
	if _, err := svc.CreateVacancy(ctx, co, adminAcc, VacancyInput{Title: "X", DepartmentID: ptrUUID(uuid.New())}); !isInputErr(err) {
		t.Fatalf("departemen asing harus InputError, dapat %v", err)
	}
	if list, err := svc.ListVacancies(ctx, co, "open", "staff"); err != nil || len(list) != 1 || list[0].ID != v.ID {
		t.Fatalf("daftar lowongan salah: %+v err=%v", list, err)
	}

	a, err := svc.CreateApplicant(ctx, co, adminAcc, ApplicantInput{VacancyID: &v.ID, Name: "Rina Pelamar", Email: "RINA@contoh.id", Source: "portal"})
	if err != nil || a.Name != "Rina Pelamar" || a.Email != "rina@contoh.id" || a.Stage != "screening" || a.VacancyTitle != "Staff HR" {
		t.Fatalf("buat pelamar salah: %+v err=%v", a, err)
	}
	if _, err := svc.CreateApplicant(ctx, co, adminAcc, ApplicantInput{VacancyID: &v.ID, Name: "Rina Ganda", Email: "rina@contoh.id"}); !errors.Is(err, ErrConflict) {
		t.Fatalf("email ganda harus ErrConflict, dapat %v", err)
	}
	if _, err := svc.CreateApplicant(ctx, co, adminAcc, ApplicantInput{VacancyID: &v.ID, Name: "X", Stage: "hired"}); !isInputErr(err) {
		t.Fatalf("stage hired manual harus InputError, dapat %v", err)
	}

	// Lowongan ditutup: tidak menerima pelamar baru, pelamar lama tetap bisa diubah.
	if _, err := svc.UpdateVacancy(ctx, co, adminAcc, v.ID, VacancyInput{Title: "Staff HR", DepartmentID: &deptID, Headcount: 2, Status: "closed"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateApplicant(ctx, co, adminAcc, ApplicantInput{VacancyID: &v.ID, Name: "Baru"}); !errors.Is(err, ErrClosed) {
		t.Fatalf("lowongan tutup harus ErrClosed, dapat %v", err)
	}
	upd, err := svc.UpdateApplicant(ctx, co, adminAcc, a.ID, ApplicantInput{Name: "Rina Pelamar", Email: "rina@contoh.id", Stage: "interview", Note: "lolos screening"})
	if err != nil || upd.Stage != "interview" || upd.Note != "lolos screening" {
		t.Fatalf("ubah pelamar salah: %+v err=%v", upd, err)
	}
	if _, err := svc.UpdateVacancy(ctx, co, adminAcc, v.ID, VacancyInput{Title: "Staff HR", DepartmentID: &deptID, Headcount: 2, Status: "open"}); err != nil {
		t.Fatal(err)
	}

	// Terima pelamar: data karyawan dibuat, pelamar jadi hired, tidak bisa diterima dua kali.
	hired, err := svc.Hire(ctx, co, adminAcc, a.ID, HireInput{EmployeeNo: "EMP-100"})
	if err != nil || hired.Stage != "hired" || hired.EmployeeID == nil || hired.EmployeeNo != "EMP-100" {
		t.Fatalf("terima pelamar salah: %+v err=%v", hired, err)
	}
	var empName, empDept, empStatus string
	if err := db.WithCompany(ctx, app, co, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT e.name, COALESCE(d.name,''), e.status FROM employees e
			LEFT JOIN departments d ON d.company_id=e.company_id AND d.id=e.department_id
			WHERE e.company_id=$1 AND e.id=$2`, co, *hired.EmployeeID).Scan(&empName, &empDept, &empStatus)
	}); err != nil || empName != "Rina Pelamar" || empDept != "HRD" || empStatus != "active" {
		t.Fatalf("karyawan hasil rekrutmen salah: name=%q dept=%q status=%q err=%v", empName, empDept, empStatus, err)
	}
	if _, err := svc.Hire(ctx, co, adminAcc, a.ID, HireInput{EmployeeNo: "EMP-101"}); !errors.Is(err, ErrHired) {
		t.Fatalf("terima dua kali harus ErrHired, dapat %v", err)
	}
	if _, err := svc.UpdateApplicant(ctx, co, adminAcc, a.ID, ApplicantInput{Name: "Rina Pelamar", Stage: "offered"}); !errors.Is(err, ErrHired) {
		t.Fatalf("ubah pelamar hired harus ErrHired, dapat %v", err)
	}
	if err := svc.DeleteApplicant(ctx, co, adminAcc, a.ID); !errors.Is(err, ErrHired) {
		t.Fatalf("hapus pelamar hired harus ErrHired, dapat %v", err)
	}

	// Lowongan yang masih punya pelamar tidak bisa dihapus.
	if err := svc.DeleteVacancy(ctx, co, adminAcc, v.ID); !errors.Is(err, ErrInUse) {
		t.Fatalf("hapus lowongan berpelamar harus ErrInUse, dapat %v", err)
	}

	// HTTP.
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
	if rec := call(http.MethodGet, "/api/v1/recruitment/vacancies", ""); rec.Code != http.StatusOK {
		t.Fatalf("GET lowongan = %d: %s", rec.Code, rec.Body.String())
	}
	if rec := call(http.MethodPost, "/api/v1/recruitment/vacancies", `{"title":"Sales","headcount":1}`); rec.Code != http.StatusCreated {
		t.Fatalf("POST lowongan = %d: %s", rec.Code, rec.Body.String())
	}
	var mv Vacancy
	if rec := call(http.MethodGet, "/api/v1/recruitment/applicants?vacancy_id="+v.ID.String(), ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Rina Pelamar") {
		t.Fatalf("GET pelamar = %d: %s", rec.Code, rec.Body.String())
	}
	rec := call(http.MethodPost, "/api/v1/recruitment/applicants", `{"vacancy_id":"`+v.ID.String()+`","name":"Tono","email":"tono@contoh.id"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST pelamar = %d: %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &mv); err != nil {
		t.Fatal(err)
	}
	// Lowongan baru untuk HTTP hire.
	var nvID uuid.UUID
	if err := json.Unmarshal(call(http.MethodPost, "/api/v1/recruitment/vacancies", `{"title":"Gudang"}`).Body.Bytes(), &mv); err != nil {
		t.Fatal(err)
	}
	nvID = mv.ID
	rec = call(http.MethodPost, "/api/v1/recruitment/applicants", `{"vacancy_id":"`+nvID.String()+`","name":"Sari"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST pelamar 2 = %d: %s", rec.Code, rec.Body.String())
	}
	var apl Applicant
	if err := json.Unmarshal(rec.Body.Bytes(), &apl); err != nil {
		t.Fatal(err)
	}
	if rec := call(http.MethodPost, "/api/v1/recruitment/applicants/"+apl.ID.String()+"/hire", `{"employee_no":"EMP-200","join_date":"2026-12-01"}`); rec.Code != http.StatusOK {
		t.Fatalf("POST hire = %d: %s", rec.Code, rec.Body.String())
	}
	if rec := call(http.MethodDelete, "/api/v1/recruitment/vacancies/"+v.ID.String(), ""); rec.Code != http.StatusConflict {
		t.Fatalf("DELETE lowongan berpelamar = %d: %s", rec.Code, rec.Body.String())
	}
}

func ptrUUID(id uuid.UUID) *uuid.UUID { return &id }
