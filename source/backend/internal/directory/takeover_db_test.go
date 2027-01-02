package directory

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"eraya-hr/backend/internal/attendance"
	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/employee"
	"eraya-hr/backend/internal/org"
)

// Pemeriksaan keamanan 2 Januari 2027: akun orang tidak bisa diambil alih lewat perusahaan atau peran lain, presensi semua orang
// tertutup untuk karyawan biasa, dan karyawan nonaktif tidak bisa masuk.
func TestTakeoverDB(t *testing.T) {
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
	svc, emp := New(app), employee.New(app)
	au := auth.New(app, []byte("0123456789abcdef0123456789abcdef"), time.Hour, 24*time.Hour)
	r := chi.NewRouter()
	NewHandler(svc, au).Routes(r)
	attendance.NewHandler(attendance.New(app, org.New(app), emp), au).Routes(r)
	employee.NewHandler(emp, au).Routes(r)
	call := func(tok, device, method, path, body string) (int, string) {
		q := httptest.NewRequest(method, path, strings.NewReader(body))
		q.Header.Set("Authorization", "Bearer "+tok)
		if device != "" {
			q.Header.Set("X-Device-ID", device)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, q)
		return w.Code, w.Body.String()
	}
	want := func(what string, status int, part, tok, device, method, path, body string) {
		t.Helper()
		if c, out := call(tok, device, method, path, body); c != status || !strings.Contains(out, part) {
			t.Errorf("%s: %d %s, ingin %d %s", what, c, out, status, part)
		}
	}
	const pw = "Rahasia123!"
	mail := func(n string) string { return n + uuid.NewString() + "@takeover.test" }
	account := func(m string) (id uuid.UUID) {
		if err := owner.QueryRow(ctx, `SELECT id FROM accounts WHERE lower(email)=$1`, m).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	boot := func(n string) (Company, uuid.UUID) {
		m := mail(n)
		co, err := svc.Bootstrap(ctx, BootstrapInput{Email: m, Name: "Pemilik", Password: pw, Organization: n, Company: n})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = owner.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, co.OrganizationID) })
		return co, account(m)
	}
	member := func(co Company, by uuid.UUID, n, role string) (string, uuid.UUID) {
		m := mail(n)
		x, err := svc.CreateMember(ctx, co.ID, by, MemberInput{Email: m, Name: n, Password: pw, Role: role})
		if err != nil {
			t.Fatal(err)
		}
		return m, x.AccountID
	}
	login := func(m string) string {
		p, err := au.LoginChannel(ctx, m, pw, "", auth.ChannelWeb)
		if err != nil {
			t.Fatal(err)
		}
		return p.AccessToken
	}
	a, aOwner := boot("a")
	b, bOwner := boot("b")

	// Admin HR perusahaan B menjadikan admin HR perusahaan A anggotanya, lalu mencoba mengambil akunnya.
	hrA, hrAID := member(a, aOwner, "hra", "admin_hr")
	hrB, hrBID := member(b, bOwner, "hrb", "admin_hr")
	if _, err := svc.CreateMember(ctx, b.ID, hrBID, MemberInput{Email: hrA, Role: "employee"}); err != nil {
		t.Fatal(err)
	}
	tokB := login(hrB)
	path := "/api/v1/members/" + hrAID.String()
	want("sandi lintas perusahaan", 403, "HR-DIR-021", tokB, "", "PUT", path+"/password", `{"password":"Diambil99!"}`)
	want("verifikasi lintas perusahaan", 403, "HR-DIR-021", tokB, "", "POST", path+"/verify-email", "")
	eB, err := emp.Create(ctx, b.ID, bOwner, employee.EmployeeInput{EmployeeNo: "B1", Name: "Rangkap"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := emp.LinkLogin(ctx, b.ID, hrBID, eB.ID, &hrAID); err != nil {
		t.Fatalf("menautkan karyawan yang bekerja di dua perusahaan tetap boleh: %v", err)
	}
	for _, body := range []string{`{"password":"Diambil99!"}`, `{"username":"diambil` + uuid.NewString()[:6] + `"}`} {
		want("login karyawan lintas perusahaan", 403, "HR-EMP-022", tokB, "", "PUT", "/api/v1/employees/"+eB.ID.String()+"/login", body)
	}
	login(hrA) // sandinya masih yang lama
	if err := svc.SetMemberPassword(ctx, a.ID, aOwner, hrAID, PasswordInput{Password: pw}); err != nil {
		t.Errorf("perusahaan asalnya tetap bisa: %v", err)
	}
	if _, err := svc.UpdateMemberRole(ctx, b.ID, bOwner, hrAID, RoleInput{Role: "manager"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetMemberPassword(ctx, a.ID, aOwner, hrAID, PasswordInput{Password: pw}); !errors.Is(err, auth.ErrShared) {
		t.Errorf("akun yang jadi manajer di B, oleh pemilik A: %v", err)
	}
	if _, err := svc.CreateMember(ctx, b.ID, bOwner, MemberInput{Email: mustEmail(t, owner.QueryRow(ctx, `SELECT email FROM accounts WHERE id=$1`, aOwner)), Role: "admin_hr"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetMemberPassword(ctx, a.ID, aOwner, hrAID, PasswordInput{Password: pw}); err != nil {
		t.Errorf("admin di kedua perusahaan: %v", err)
	}

	// Peran yang hanya mengurus anggota tidak bisa memberi, atau mengambil, peran yang lebih tinggi.
	if _, err := svc.CreateRole(ctx, auth.Principal{AccountID: aOwner, CompanyID: a.ID, Role: "owner"}, RoleDefInput{Name: "Petugas Akun", Permissions: []string{"members:view", "members:create", "members:edit", "attendance:view", "leave:view", "web:view"}}); err != nil {
		t.Fatal(err)
	}
	clerk, _ := member(a, aOwner, "petugas", "Petugas Akun")
	hrA2, hrA2ID := member(a, aOwner, "hra2", "admin_hr")
	tokC := login(clerk)
	want("membuat admin HR", 403, "HR-DIR-014", tokC, "", "POST", "/api/v1/members", `{"email":"`+mail("baru")+`","name":"N","password":"`+pw+`","role":"admin_hr"}`)
	want("sandi admin HR", 403, "HR-DIR-014", tokC, "", "PUT", "/api/v1/members/"+hrA2ID.String()+"/password", `{"password":"Diambil99!"}`)
	want("membuat karyawan", 201, "", tokC, "", "POST", "/api/v1/members", `{"email":"`+mail("karyawan")+`","name":"N","password":"`+pw+`","role":"employee"}`)
	for _, role := range []string{"employee", "manager", "payroll_staff", "auditor", "admin_hr"} { // admin_hr tetap bisa mengangkat semuanya
		want("admin HR mengangkat "+role, 201, "", login(hrA2), "", "POST", "/api/v1/members", `{"email":"`+mail(role)+`","name":"N","password":"`+pw+`","role":"`+role+`"}`)
	}

	// Karyawan biasa, lalu karyawan nonaktif.
	e, err := emp.Create(ctx, a.ID, aOwner, employee.EmployeeInput{EmployeeNo: "A1", Name: "Biasa"})
	if err != nil {
		t.Fatal(err)
	}
	user := "biasa" + uuid.NewString()[:6]
	if _, err := emp.SetLogin(ctx, a.ID, aOwner, e.ID, true, employee.LoginInput{Username: user, Password: pw}); err != nil {
		t.Fatal(err)
	}
	mob, err := au.LoginChannel(ctx, user, pw, "", auth.ChannelMobile)
	if err != nil {
		t.Fatal(err)
	}
	day := time.Now().Format(time.DateOnly)
	for _, p := range []string{"/api/v1/attendance", "/api/v1/attendance/export?from=" + day + "&to=" + day, "/api/v1/attendance/report?from=" + day + "&to=" + day} {
		want("presensi semua orang oleh karyawan", 403, "HR-AUTH-004", mob.AccessToken, "hp", "GET", p, "")
		want("presensi semua orang oleh admin HR", 200, "", login(hrA2), "", "GET", p, "")
	}
	want("presensi sendiri", 200, "", mob.AccessToken, "hp", "GET", "/api/mobile/v1/me/attendance", "")
	in := employee.EmployeeInput{EmployeeNo: "A1", Name: "Biasa", JoinDate: e.JoinDate, EmploymentStatus: e.EmploymentStatus}
	status := func(s string) func() error {
		return func() error { in.Status = s; _, err := emp.Update(ctx, a.ID, aOwner, e.ID, in); return err }
	}
	for _, x := range []struct {
		name string
		f    func() error
		in   bool
	}{{"nonaktif", func() error { return emp.Deactivate(ctx, a.ID, aOwner, e.ID) }, false}, {"aktif lagi", func() error { return emp.Activate(ctx, a.ID, aOwner, e.ID) }, true},
		{"nonaktif lewat edit", status("inactive"), false}, {"aktif lewat edit", status("active"), true}} {
		if err := x.f(); err != nil {
			t.Fatalf("%s: %v", x.name, err)
		}
		c, _ := call(mob.AccessToken, "hp", "GET", "/api/mobile/v1/me/attendance", "")
		_, err := au.LoginChannel(ctx, user, pw, "", auth.ChannelMobile)
		if (c == http.StatusOK) != x.in || (err == nil) != x.in || !x.in && !errors.Is(err, auth.ErrNoApp) {
			t.Errorf("%s: token lama %d, login %v", x.name, c, err)
		}
	}
}

func mustEmail(t *testing.T, r interface{ Scan(...any) error }) (s string) {
	t.Helper()
	if err := r.Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}
