package directory

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/employee"
	"eraya-hr/backend/internal/org"
	"eraya-hr/backend/internal/rbac"
)

// Peran dinamis, akun login karyawan tanpa email (username), izin kanal web/mobile, dan tim.
func TestRolesUsernameTeamsDB(t *testing.T) {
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

	svc := New(app)
	ownerEmail := uuid.NewString() + "@peran.test"
	co, err := svc.Bootstrap(ctx, BootstrapInput{Email: ownerEmail, Name: "Pemilik", Password: "Rahasia123!", Organization: "Peran Org", Company: "Peran Co"})
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, co.OrganizationID) //nolint:errcheck // bersih-bersih
	var ownerID uuid.UUID
	if err := owner.QueryRow(ctx, `SELECT id FROM accounts WHERE lower(email)=$1`, ownerEmail).Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	authSvc := auth.New(app, []byte("0123456789abcdef0123456789abcdef"), time.Hour, 24*time.Hour)

	// owner = Administrator: semua izin katalog termasuk kanal.
	ownerLogin, err := authSvc.LoginChannel(ctx, ownerEmail, "Rahasia123!", "", auth.ChannelWeb)
	if err != nil {
		t.Fatalf("login owner: %v", err)
	}
	ownerP := auth.Principal{AccountID: ownerID, CompanyID: co.ID, Role: "owner"}

	// Peran dinamis: buat, ubah izin, tolak izin tak dikenal, hapus.
	role, err := svc.CreateRole(ctx, ownerP, RoleDefInput{Name: "Ketua Ruangan", Permissions: []string{"attendance:view", "attendance:approve", "mobile:view"}})
	if err != nil {
		t.Fatalf("buat peran: %v", err)
	}
	if _, err := svc.CreateRole(ctx, ownerP, RoleDefInput{Name: "ketua ruangan"}); !errors.Is(err, ErrRoleTaken) {
		t.Fatalf("nama ganda: %v", err)
	}
	if _, err := svc.CreateRole(ctx, ownerP, RoleDefInput{Name: "X", Permissions: []string{"foo:bar"}}); err == nil {
		t.Fatal("izin tak dikenal harus ditolak")
	}
	// Non-owner tidak boleh memberi izin yang tidak dimilikinya.
	hr := auth.Principal{AccountID: uuid.New(), CompanyID: co.ID, Role: "admin_hr", Perms: map[rbac.Perm]bool{{Module: "members", Action: "edit"}: true}}
	if _, err := svc.UpdateRole(ctx, hr, role.ID, RoleDefInput{Permissions: []string{"payroll:approve"}}); !errors.Is(err, ErrEscalation) {
		t.Fatalf("eskalasi: %v", err)
	}
	if _, err := svc.UpdateRole(ctx, ownerP, role.ID, RoleDefInput{Permissions: []string{"attendance:view", "mobile:view"}}); err != nil {
		t.Fatalf("ubah peran: %v", err)
	}
	// Nama tampilan: kunci peran tetap, kosong = tidak berubah, tidak boleh sama dengan peran lain.
	if r, err := svc.UpdateRole(ctx, ownerP, role.ID, RoleDefInput{Label: " Kepala Ruang ", Permissions: []string{"attendance:view", "mobile:view"}}); err != nil || r.Name != "Ketua Ruangan" || r.Label != "Kepala Ruang" {
		t.Fatalf("ubah nama tampilan: %+v %v", r, err)
	}
	if r, err := svc.UpdateRole(ctx, ownerP, role.ID, RoleDefInput{Permissions: []string{"attendance:view", "mobile:view"}}); err != nil || r.Label != "Kepala Ruang" {
		t.Fatalf("nama tampilan kosong harus tetap: %+v %v", r, err)
	}
	for _, taken := range []string{"pemilik", "admin_hr"} {
		if _, err := svc.UpdateRole(ctx, ownerP, role.ID, RoleDefInput{Label: taken}); !errors.Is(err, ErrRoleTaken) {
			t.Fatalf("nama tampilan %q milik peran lain: %v", taken, err)
		}
	}
	if _, err := svc.CreateRole(ctx, ownerP, RoleDefInput{Name: "Admin Human Resource"}); !errors.Is(err, ErrRoleTaken) {
		t.Fatalf("nama sama dengan nama tampilan peran lain: %v", err)
	}
	roles, err := svc.ListRoles(ctx, co.ID)
	if err != nil {
		t.Fatal(err)
	}
	var ownerRoleID, employeeRoleID uuid.UUID
	for _, r := range roles {
		switch r.Name {
		case "owner":
			ownerRoleID = r.ID
		case "employee":
			employeeRoleID = r.ID
		}
	}
	if _, err := svc.UpdateRole(ctx, ownerP, ownerRoleID, RoleDefInput{}); !errors.Is(err, ErrOwnerRole) {
		t.Fatalf("owner harus terkunci: %v", err)
	}
	if err := svc.DeleteRole(ctx, ownerP, employeeRoleID); !errors.Is(err, ErrRoleLocked) {
		t.Fatalf("peran sistem tidak boleh dihapus: %v", err)
	}

	// Akun login karyawan tanpa email.
	empSvc := employee.New(app)
	emp, err := empSvc.Create(ctx, co.ID, ownerID, employee.EmployeeInput{EmployeeNo: "P001", Name: "Budi Perawat"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := empSvc.SetLogin(ctx, co.ID, ownerID, emp.ID, true, employee.LoginInput{Username: "Budi.S"}); err == nil {
		t.Fatal("akun baru tanpa kata sandi harus ditolak")
	}
	li, err := empSvc.SetLogin(ctx, co.ID, ownerID, emp.ID, false, employee.LoginInput{Username: "budi.s" + co.ID.String()[:6], Password: "SandiBudi1"})
	if err != nil || li.AccountID == nil || li.Role != "employee" || li.Email != "" {
		t.Fatalf("buat akun login: %+v %v", li, err)
	}
	defer owner.Exec(ctx, `DELETE FROM accounts WHERE id=$1`, *li.AccountID) //nolint:errcheck // bersih-bersih
	// Peran employee bawaan: mobile ya, web tidak.
	if _, err := authSvc.LoginChannel(ctx, li.Username, "SandiBudi1", "", auth.ChannelMobile); err != nil {
		t.Fatalf("login mobile dengan username: %v", err)
	}
	if _, err := authSvc.LoginChannel(ctx, li.Username, "SandiBudi1", "", auth.ChannelWeb); !errors.Is(err, auth.ErrChannel) {
		t.Fatalf("login web employee harus ditolak: %v", err)
	}
	// Username dipakai karyawan lain → konflik.
	emp2, err := empSvc.Create(ctx, co.ID, ownerID, employee.EmployeeInput{EmployeeNo: "P002", Name: "Sari"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := empSvc.SetLogin(ctx, co.ID, ownerID, emp2.ID, true, employee.LoginInput{Username: li.Username, Password: "SandiSari1"}); !errors.Is(err, employee.ErrUsernameTaken) {
		t.Fatalf("username ganda: %v", err)
	}
	// Ganti kata sandi akun employee tanpa members:edit boleh.
	if _, err := empSvc.SetLogin(ctx, co.ID, ownerID, emp.ID, false, employee.LoginInput{Password: "SandiBaru22"}); err != nil {
		t.Fatalf("ganti sandi: %v", err)
	}
	// Middleware: token mobile dipakai tanpa X-Device-ID (web) → 403 HR-AUTH-020.
	mob, err := authSvc.LoginChannel(ctx, li.Username, "SandiBaru22", "", auth.ChannelMobile)
	if err != nil {
		t.Fatal(err)
	}
	router := chi.NewRouter()
	org.NewHandler(org.New(app), authSvc).Routes(router)
	call := func(token, device string) int {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/teams", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		if device != "" {
			req.Header.Set("X-Device-ID", device)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec.Code
	}
	if code := call(mob.AccessToken, ""); code != http.StatusForbidden {
		t.Fatalf("akses web token employee = %d", code)
	}
	if code := call(ownerLogin.AccessToken, ""); code != http.StatusOK {
		t.Fatalf("owner GET teams = %d", code)
	}

	// Tim: ketua otomatis anggota, pindah tim melepas jabatan ketua lama, hapus anggota.
	orgSvc := org.New(app)
	t1, err := orgSvc.SaveTeam(ctx, co.ID, ownerID, nil, org.TeamInput{Name: "Ruang Melati", LeaderID: &emp.ID})
	if err != nil {
		t.Fatal(err)
	}
	t2, err := orgSvc.SaveTeam(ctx, co.ID, ownerID, nil, org.TeamInput{Name: "Ruang Mawar", MemberIDs: []uuid.UUID{emp.ID, emp2.ID}})
	if err != nil {
		t.Fatal(err)
	}
	teams, err := orgSvc.ListTeams(ctx, co.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, tm := range teams {
		if tm.ID == t1 && (len(tm.Members) != 0 || tm.LeaderID != nil) {
			t.Fatalf("tim lama harus kosong tanpa ketua: %+v", tm)
		}
		if tm.ID == t2 && len(tm.Members) != 2 {
			t.Fatalf("tim baru harus 2 anggota: %+v", tm)
		}
	}
	if _, err := orgSvc.SaveTeam(ctx, co.ID, ownerID, &t2, org.TeamInput{Name: "Ruang Mawar"}); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.WithCompany(ctx, app, co.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*) FROM team_members WHERE company_id=$1`, co.ID).Scan(&n)
	}); err != nil || n != 0 {
		t.Fatalf("anggota harus terhapus: n=%d err=%v", n, err)
	}
	if _, err := orgSvc.SaveTeam(ctx, co.ID, ownerID, nil, org.TeamInput{Name: "ruang mawar"}); !errors.Is(err, org.ErrConflict) {
		t.Fatalf("nama tim ganda: %v", err)
	}

	// Peran buatan yang dipakai anggota tidak bisa dihapus; setelah dilepas bisa.
	if _, err := svc.UpdateMemberRole(ctx, co.ID, ownerID, *li.AccountID, RoleInput{Role: "Ketua Ruangan"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteRole(ctx, ownerP, role.ID); !errors.Is(err, ErrRoleInUse) {
		t.Fatalf("peran dipakai: %v", err)
	}
	if _, err := svc.UpdateMemberRole(ctx, co.ID, ownerID, *li.AccountID, RoleInput{Role: "employee"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteRole(ctx, ownerP, role.ID); err != nil {
		t.Fatalf("hapus peran: %v", err)
	}
}
