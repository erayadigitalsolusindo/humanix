package directory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/employee"
)

// Akses aplikasi HR/IAS: siapa yang boleh mengubah, jalur ganti sandi/verifikasi email, dan akun khusus IAS.
func TestAppAccessDB(t *testing.T) {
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

	const pass = "Rahasia123!"
	suffix := uuid.NewString()[:8]
	mail := func(n string) string { return n + "-" + suffix + "@akses.test" }
	defer owner.Exec(ctx, `DELETE FROM accounts WHERE email LIKE $1`, "%-"+suffix+"@akses.test") //nolint:errcheck // bersih-bersih
	svc, empSvc := New(app), employee.New(app)
	authSvc := auth.New(app, []byte("0123456789abcdef0123456789abcdef"), time.Hour, 24*time.Hour)
	authSvc.SetIASWebURL("https://ias.test/", true)

	company := func(n string) (Company, uuid.UUID) {
		co, err := svc.Bootstrap(ctx, BootstrapInput{Email: mail(n), Name: n, Password: pass, Company: n})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if o, err := db.Connect(ctx, ownerDSN); err == nil {
				o.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, co.OrganizationID) //nolint:errcheck // bersih-bersih
				o.Close()
			}
		})
		var id uuid.UUID
		if err := owner.QueryRow(ctx, `SELECT id FROM accounts WHERE email=$1`, mail(n)).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return co, id
	}
	co, ownerID := company("pemilik")
	co2, owner2ID := company("pemilik2")
	add := func(c Company, actor uuid.UUID, n, role string) uuid.UUID {
		m, err := svc.CreateMember(ctx, c.ID, actor, MemberInput{Email: mail(n), Name: n, Password: pass, Role: role})
		if err != nil {
			t.Fatalf("tambah %s: %v", n, err)
		}
		if !slices.Equal(m.Apps, []string{"hr"}) {
			t.Fatalf("anggota baru harus punya hr saja: %v", m.Apps)
		}
		return m.AccountID
	}
	hrID := add(co, ownerID, "hr", "admin_hr")
	userID := add(co, ownerID, "user", "employee")

	router := chi.NewRouter()
	NewHandler(svc, authSvc).Routes(router)
	employee.NewHandler(empSvc, authSvc).Routes(router)
	auth.NewHandler(authSvc, auth.NewSSO(auth.SSOConfig{}, "")).Routes(router)
	call := func(method, path, token, device, body string) (int, map[string]any) {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if device != "" {
			req.Header.Set("X-Device-ID", device)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		out := map[string]any{}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	code := func(out map[string]any) string {
		e, _ := out["error"].(map[string]any)
		s, _ := e["code"].(string)
		return s
	}
	login := func(n string) string {
		p, err := authSvc.LoginChannel(ctx, mail(n), pass, "", auth.ChannelWeb)
		if err != nil {
			t.Fatalf("login %s: %v", n, err)
		}
		return p.AccessToken
	}
	ownerTok, hrTok := login("pemilik"), login("hr")
	appsPath := func(id uuid.UUID) string { return "/api/v1/members/" + id.String() + "/apps" }

	// Hanya app_access:edit yang boleh mengubah; admin_hr bawaan tidak, dan tidak melihat isinya.
	if c, _ := call("PUT", appsPath(userID), hrTok, "", `{"apps":["hr","ias"],"ias_role":"kasir"}`); c != http.StatusForbidden {
		t.Fatalf("admin_hr mengubah akses = %d", c)
	}
	if _, out := call("GET", "/api/v1/members", hrTok, "", ""); strings.Contains(fmt.Sprint(out), "apps") {
		t.Fatalf("akses aplikasi tidak boleh terlihat tanpa app_access:view: %v", out)
	}
	for _, body := range []string{`{}`, `{"apps":["hr","xx"]}`, `{"apps":["ias"]}`} {
		if c, _ := call("PUT", appsPath(userID), ownerTok, "", body); c != http.StatusBadRequest {
			t.Fatalf("input %s = %d", body, c)
		}
	}
	if c, out := call("PUT", appsPath(ownerID), ownerTok, "", `{"apps":["ias"],"ias_role":"admin"}`); c != http.StatusForbidden || code(out) != "HR-DIR-016" {
		t.Fatalf("hr owner dicabut = %d %v", c, out)
	}
	if err := svc.SetMemberPassword(ctx, co.ID, hrID, userID, PasswordInput{Password: pass}); err != nil {
		t.Fatalf("sandi akun tanpa IAS boleh diganti admin_hr: %v", err)
	}

	set := func(c Company, actor, id uuid.UUID, role string, apps ...string) Member {
		if apps == nil {
			apps = []string{}
		}
		m, err := svc.SetMemberApps(ctx, c.ID, actor, id, AppsInput{Apps: apps, IASRole: role})
		if err != nil {
			t.Fatalf("set apps %v: %v", apps, err)
		}
		return m
	}
	if m := set(co, ownerID, userID, "kasir", "ias", "hr"); !m.IASSyncPending || m.IASRole != "kasir" || !slices.Equal(m.Apps, []string{"hr", "ias"}) {
		t.Fatalf("akses tersimpan: %+v", m)
	}
	var logs int
	if err := owner.QueryRow(ctx, `SELECT count(*) FROM activity_log WHERE company_id=$1 AND action='member.apps'`, co.ID).Scan(&logs); err != nil || logs != 1 {
		t.Fatalf("activity_log = %d %v", logs, err)
	}

	// Semua jalur ganti sandi/verifikasi email akun ber-akses IAS: admin_hr ditolak, owner boleh.
	emp, err := empSvc.Create(ctx, co.ID, ownerID, employee.EmployeeInput{EmployeeNo: "A001", Name: "User"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, `UPDATE employees SET account_id=$2 WHERE id=$1`, emp.ID, userID); err != nil {
		t.Fatal(err)
	}
	guarded := func(c Company, actor uuid.UUID) []error {
		_, e1 := svc.VerifyMemberEmail(ctx, c.ID, actor, userID)
		e2 := svc.SetMemberPassword(ctx, c.ID, actor, userID, PasswordInput{Password: pass})
		if c.ID != co.ID {
			return []error{e1, e2}
		}
		_, e3 := empSvc.SetLogin(ctx, c.ID, actor, emp.ID, true, employee.LoginInput{Password: pass})
		return []error{e1, e2, e3}
	}
	for i, err := range guarded(co, hrID) {
		if !errors.Is(err, auth.ErrAppAccess) {
			t.Fatalf("jalur %d oleh admin_hr: %v", i, err)
		}
	}
	if c, out := call("PUT", "/api/v1/employees/"+emp.ID.String()+"/login", hrTok, "", `{"username":"","password":"Rahasia123!"}`); c != http.StatusForbidden || code(out) != "HR-EMP-008" {
		t.Fatalf("HTTP akun login = %d %v", c, out)
	}
	// Owner perusahaan lain tidak bisa mengambil alih akun lewat perusahaannya sendiri.
	if _, err := svc.CreateMember(ctx, co2.ID, owner2ID, MemberInput{Email: mail("user"), Role: "employee"}); err != nil {
		t.Fatal(err)
	}
	for i, err := range guarded(co2, owner2ID) {
		if !errors.Is(err, auth.ErrAppAccess) {
			t.Fatalf("lintas perusahaan jalur %d: %v", i, err)
		}
	}
	for i, err := range guarded(co, ownerID) {
		if err != nil {
			t.Fatalf("jalur %d oleh owner: %v", i, err)
		}
	}
	// Pemegang app_access:edit tanpa IAS ikut dilindungi, dan perannya tidak bisa dibagikan admin_hr.
	ownerP := auth.Principal{AccountID: ownerID, CompanyID: co.ID, Role: "owner"}
	if _, err := svc.CreateRole(ctx, ownerP, RoleDefInput{Name: "Admin Akses", Permissions: []string{"app_access:view", "app_access:edit", "web:view"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateMember(ctx, co.ID, hrID, MemberInput{Email: mail("susup"), Name: "s", Password: pass, Role: "Admin Akses"}); !errors.Is(err, auth.ErrAppAccess) {
		t.Fatalf("buat anggota ber-app_access oleh admin_hr: %v", err)
	}
	if _, err := svc.UpdateMemberRole(ctx, co.ID, hrID, userID, RoleInput{Role: "Admin Akses"}); !errors.Is(err, auth.ErrAppAccess) {
		t.Fatalf("beri peran app_access oleh admin_hr: %v", err)
	}
	adminID := add(co, ownerID, "akses", "Admin Akses")
	if err := svc.SetMemberPassword(ctx, co.ID, hrID, adminID, PasswordInput{Password: pass}); !errors.Is(err, auth.ErrAppAccess) {
		t.Fatalf("sandi pemegang app_access oleh admin_hr: %v", err)
	}

	// Akun login karyawan dipilih dari anggota: hanya akun yang belum tertaut, satu akun satu karyawan.
	emp2, err := empSvc.Create(ctx, co.ID, ownerID, employee.EmployeeInput{EmployeeNo: "A002", Name: "Dua"})
	if err != nil {
		t.Fatal(err)
	}
	linkPath := "/api/v1/employees/" + emp2.ID.String() + "/login/account"
	link := func(tok, id string) (int, map[string]any) {
		return call("PUT", linkPath, tok, "", `{"account_id":`+id+`}`)
	}
	q := func(id uuid.UUID) string { return `"` + id.String() + `"` }
	if c, out := call("GET", "/api/v1/employees/login-accounts", hrTok, "", ""); c != http.StatusOK || strings.Contains(fmt.Sprint(out), userID.String()) || !strings.Contains(fmt.Sprint(out), hrID.String()) {
		t.Fatalf("akun yang bisa dipilih = %d %v", c, out)
	}
	if c, out := link(ownerTok, q(userID)); c != http.StatusConflict || code(out) != "HR-EMP-012" {
		t.Fatalf("akun milik karyawan lain = %d %v", c, out)
	}
	if c, _ := link(ownerTok, q(owner2ID)); c != http.StatusBadRequest {
		t.Fatalf("akun perusahaan lain = %d", c)
	}
	if c, out := link(hrTok, q(ownerID)); c != http.StatusForbidden || code(out) != "HR-EMP-008" {
		t.Fatalf("admin_hr menautkan akun owner = %d %v", c, out)
	}
	if c, out := link(ownerTok, q(ownerID)); c != http.StatusOK || out["account_id"] != ownerID.String() {
		t.Fatalf("owner menautkan akunnya = %d %v", c, out)
	}
	if c, out := link(hrTok, q(hrID)); c != http.StatusForbidden || code(out) != "HR-EMP-008" {
		t.Fatalf("admin_hr mengambil alih karyawan milik owner = %d %v", c, out)
	}
	if c, out := link(ownerTok, "null"); c != http.StatusOK || out["account_id"] != nil {
		t.Fatalf("lepas tautan = %d %v", c, out)
	}
	if c, out := link(hrTok, q(hrID)); c != http.StatusOK || out["role"] != "admin_hr" {
		t.Fatalf("admin_hr menautkan akun biasa = %d %v", c, out)
	}

	// Akun khusus IAS: login web boleh walau peran employee tanpa web:view, hanya /auth/* yang terbuka.
	set(co2, owner2ID, userID, "") // tanpa akses di perusahaan kedua
	set(co, ownerID, userID, "kasir", "ias")
	tok := login("user")
	c, me := call("GET", "/api/v1/auth/me", tok, "", "")
	if c != http.StatusOK || fmt.Sprint(me["apps"]) != "[ias]" || me["ias_web_url"] != "https://ias.test" || me["ias_sso"] != true || len(me["companies"].([]any)) != 1 {
		t.Fatalf("me = %d %v", c, me)
	}
	for _, path := range []string{"/api/v1/companies", "/api/v1/employees", "/api/v1/members"} {
		for _, dev := range []string{"", "hp-1"} {
			if c, out := call("GET", path, tok, dev, ""); c != http.StatusForbidden || code(out) != "HR-AUTH-021" {
				t.Fatalf("akun IAS GET %s = %d %v", path, c, out)
			}
		}
	}
	body := fmt.Sprintf(`{"email":%q,"password":%q}`, mail("user"), pass)
	if c, out := call("POST", "/api/v1/auth/login", "", "hp-1", body); c != http.StatusForbidden || code(out) != "HR-AUTH-021" {
		t.Fatalf("login mobile akun IAS = %d %v", c, out)
	}
	if c, out := call("POST", "/api/v1/auth/switch-company", tok, "", `{"company_id":"`+co2.ID.String()+`"}`); c != http.StatusForbidden || code(out) != "HR-AUTH-021" {
		t.Fatalf("pindah ke perusahaan tanpa akses = %d %v", c, out)
	}
	if _, err := authSvc.VerifyMember(ctx, co.ID, mail("user"), pass, ""); !errors.Is(err, auth.ErrNoApp) {
		t.Fatalf("login REST API eksternal akun IAS: %v", err)
	}
	if _, err := authSvc.LoginSSO(ctx, "https://sso.test", suffix, mail("user"), "User"); err != nil {
		t.Fatalf("SSO akun IAS: %v", err)
	}

	// Akses HR di perusahaan lain didahulukan saat login.
	set(co2, owner2ID, userID, "", "hr")
	p, err := authSvc.LoginChannel(ctx, mail("user"), pass, "", auth.ChannelMobile)
	if err != nil || p.CompanyID == nil || *p.CompanyID != co2.ID {
		t.Fatalf("perusahaan bawaan harus yang punya hr: %v %v", p.CompanyID, err)
	}

	// Tanpa aplikasi apa pun: login lokal dan SSO ditolak; mencabut IAS menandai sinkron dan mengosongkan peran.
	set(co2, owner2ID, userID, "")
	if m := set(co, ownerID, userID, "kasir"); len(m.Apps) != 0 || m.IASRole != "" || !m.IASSyncPending {
		t.Fatalf("cabut semua: %+v", m)
	}
	if _, err := authSvc.LoginChannel(ctx, mail("user"), pass, "", auth.ChannelWeb); !errors.Is(err, auth.ErrNoApp) {
		t.Fatalf("login tanpa aplikasi: %v", err)
	}
	if _, err := authSvc.LoginSSO(ctx, "https://sso.test", suffix, mail("user"), "User"); !errors.Is(err, auth.ErrNoApp) {
		t.Fatalf("SSO tanpa aplikasi: %v", err)
	}
	if m := set(co, ownerID, hrID, "", "hr"); m.IASSyncPending {
		t.Fatal("tanpa perubahan IAS tidak perlu sinkron")
	}

	// Batas laju: 6 sandi salah per akun (email & username berbagi hitungan) = terkunci, juga untuk sandi benar.
	redisURL := os.Getenv("TEST_REDIS_URL")
	if redisURL == "" {
		t.Log("TEST_REDIS_URL kosong: uji batas laju dilewati")
		return
	}
	opt, err := redis.ParseURL(redisURL)
	if err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(opt)
	defer rdb.Close()
	authSvc.SetEmailVerifier(rdb, nil)
	const ipKey = "hr:login-fail:ip:192.0.2.1" // RemoteAddr httptest
	accKey := "hr:login-fail:acc:" + hrID.String()
	rdb.Del(ctx, ipKey)
	defer rdb.Del(ctx, ipKey, accKey)
	username := "hr" + suffix
	if _, err := owner.Exec(ctx, `UPDATE accounts SET username=$2 WHERE id=$1`, hrID, username); err != nil {
		t.Fatal(err)
	}
	try := func(id, pw string) (int, string) {
		c, out := call("POST", "/api/v1/auth/login", "", "", fmt.Sprintf(`{"email":%q,"password":%q}`, id, pw))
		return c, code(out)
	}
	for i := range 4 {
		if c, _ := try(username, "salah"); c != http.StatusUnauthorized {
			t.Fatalf("gagal ke-%d = %d", i+1, c)
		}
	}
	if c, _ := try(mail("hr"), pass); c != http.StatusOK {
		t.Fatalf("sandi benar sebelum batas = %d", c)
	}
	for i := range 5 {
		c, out := call("POST", "/api/v1/auth/login", "", "", fmt.Sprintf(`{"email":%q,"password":"salah"}`, []string{username, mail("hr")}[i%2]))
		if want := fmt.Sprintf("%dx lagi", 5-i); c != http.StatusUnauthorized || !strings.Contains(fmt.Sprint(out), want) {
			t.Fatalf("hitungan harus kosong setelah berhasil; ke-%d = %d %v, mau %q", i+1, c, out, want)
		}
	}
	rdb.Expire(ctx, accKey, time.Minute) // kunci harus kembali penuh 15 menit
	if c, out := call("POST", "/api/v1/auth/login", "", "", fmt.Sprintf(`{"email":%q,"password":"salah"}`, username)); c != http.StatusTooManyRequests || !strings.Contains(fmt.Sprint(out), "tunggu 15 menit") {
		t.Fatalf("salah ke-6 harus mengunci = %d %v", c, out)
	}
	if c, e := try(mail("hr"), pass); c != http.StatusTooManyRequests || e != "HR-AUTH-022" {
		t.Fatalf("sandi benar saat terkunci = %d %s", c, e)
	}
	if c, _ := try(mail("pemilik"), pass); c != http.StatusOK {
		t.Fatalf("akun lain dari IP sama = %d", c)
	}
	if ttl := rdb.TTL(ctx, accKey).Val(); ttl <= 14*time.Minute {
		t.Fatalf("kunci harus 15 menit, ttl=%v", ttl)
	}
	rdb.Set(ctx, ipKey, 50, time.Minute)
	if c, e := try(mail("pemilik"), pass); c != http.StatusTooManyRequests || e != "HR-AUTH-022" {
		t.Fatalf("batas per IP = %d %s", c, e)
	}
}
