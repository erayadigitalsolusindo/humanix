package ias_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/directory"
	"eraya-hr/backend/internal/employee"
	"eraya-hr/backend/internal/integration/ias"
	"eraya-hr/backend/internal/payroll"
)

// fakeIAS mencatat panggilan yang diterima; fail mengganti jawaban, hold menahan panggilan yang sedang berjalan.
type fakeIAS struct {
	mu    sync.Mutex
	calls []string // "PUT staff", "DELETE", "LOGOUT <sid>"
	fail  string   // "" = berhasil; selain itu "<status> <kode galat>"
	hold  chan struct{}
	began chan struct{}
}

func (f *fakeIAS) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	if ias.Sign("ss_t", r.Header.Get("X-Siak-Timestamp"), r.Method, r.URL.RequestURI(), body) != r.Header.Get("X-Siak-Signature") {
		http.Error(w, `{"error":"invalid_credentials"}`, http.StatusUnauthorized)
		return
	}
	var in struct{ Issuer, Role, SID string }
	_ = json.Unmarshal(body, &in)
	f.mu.Lock()
	hold, fail := f.hold, f.fail
	f.mu.Unlock()
	if hold != nil {
		f.began <- struct{}{}
		<-hold
	}
	if fail != "" {
		var code int
		var msg string
		fmt.Sscan(fail, &code, &msg) //nolint:errcheck
		http.Error(w, `{"error":"`+msg+`"}`, code)
		return
	}
	if rest, ok := strings.CutPrefix(r.URL.Path, "/api/v1/role-permissions"); ok {
		if r.Method == http.MethodGet {
			w.Write([]byte(`{"roles":[{"key":"staff","permissions":[{"module":"audit","action":"view"}]}],"tree":[{"module":"audit","leaves":[{"key":"audit","acts":"v"}]}]}`)) //nolint:errcheck
			return
		}
		f.mu.Lock()
		f.calls = append(f.calls, "PERMS "+rest+" "+string(body))
		f.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method == http.MethodGet {
		w.Write([]byte(`[{"key":"owner"},{"key":"admin"},{"key":"staff"}]`)) //nolint:errcheck
		return
	}
	iss := in.Issuer
	call := r.Method
	switch {
	case r.Method == http.MethodPut:
		call = "PUT " + in.Role
	case r.Method == http.MethodDelete:
		iss = r.URL.Query().Get("issuer")
	default:
		call = "LOGOUT " + in.SID
	}
	if iss != "https://hr.test/api/oidc" {
		http.Error(w, `{"error":"issuer_mismatch"}`, http.StatusConflict)
		return
	}
	f.mu.Lock()
	f.calls = append(f.calls, call)
	f.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

func (f *fakeIAS) set(fail string) { f.mu.Lock(); f.fail = fail; f.mu.Unlock() }

// take mengembalikan lalu mengosongkan catatan panggilan.
func (f *fakeIAS) take() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	c := f.calls
	f.calls = nil
	return c
}

func TestSyncDB(t *testing.T) {
	appDSN, ownerDSN := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_DATABASE_OWNER_URL")
	if appDSN == "" || ownerDSN == "" {
		t.Skip("TEST_DATABASE_URL / TEST_DATABASE_OWNER_URL not set")
	}
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(db.Migrate(ctx, ownerDSN))
	owner, err := db.Connect(ctx, ownerDSN)
	must(err)
	defer owner.Close()
	app, err := db.Connect(ctx, appDSN)
	must(err)
	defer app.Close()

	fake := &fakeIAS{}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	const pass = "Rahasia123!"
	sfx := uuid.NewString()[:8]
	mail := func(n string) string { return n + "-" + sfx + "@sync.test" }
	defer owner.Exec(ctx, `DELETE FROM accounts WHERE email LIKE $1`, "%-"+sfx+"@sync.test") //nolint:errcheck // bersih-bersih
	dir, emp := directory.New(app), employee.New(app)
	authSvc := auth.New(app, []byte("0123456789abcdef0123456789abcdef"), time.Hour, 24*time.Hour)
	store := ias.NewStore(app, []byte("0123456789abcdef0123456789abcdef"), ias.Config{})
	syncer := ias.NewSyncer(app, store, "https://hr.test/")
	authSvc.SetIASPush(syncer.Run)
	router := chi.NewRouter()
	directory.NewHandler(dir, authSvc).Routes(router)
	employee.NewHandler(emp, authSvc).Routes(router)
	ias.NewHandler(ias.New(ias.Config{}), store, authSvc).Routes(router)
	auth.NewHandler(authSvc, auth.NewSSO(auth.SSOConfig{}, "")).Routes(router)

	co, err := dir.Bootstrap(ctx, directory.BootstrapInput{Email: mail("pemilik"), Name: "Pemilik", Password: pass, Company: "Sync A"})
	must(err)
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, co.OrganizationID) //nolint:errcheck // bersih-bersih
	var ownerID uuid.UUID
	must(owner.QueryRow(ctx, `SELECT id FROM accounts WHERE email = $1`, mail("pemilik")).Scan(&ownerID))
	lain, err := dir.CreateCompany(ctx, ownerID, directory.CompanyInput{Name: "Sync B"})
	must(err)
	add := func(n string) uuid.UUID {
		t.Helper()
		m, err := dir.CreateMember(ctx, co.ID, ownerID, directory.MemberInput{Email: mail(n), Name: n, Password: pass, Role: "admin_hr"})
		must(err)
		_, err = owner.Exec(ctx, `UPDATE accounts SET email_verified_at = now() WHERE id = $1`, m.AccountID)
		must(err)
		return m.AccountID
	}
	user := add("user")
	login := func(n string) auth.TokenPair {
		t.Helper()
		p, err := authSvc.LoginChannel(ctx, mail(n), pass, "", auth.ChannelWeb)
		must(err)
		return p
	}
	tok := login("pemilik").AccessToken
	call := func(method, path, body string) (int, map[string]any) {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		out := map[string]any{}
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	roles := func(status int, code string) map[string]any {
		t.Helper()
		c, out := call("GET", "/api/v1/integration/ias/roles", "")
		e, _ := out["error"].(map[string]any)
		if got, _ := e["code"].(string); c != status || got != code {
			t.Fatalf("roles: %d %v, mau %d %s", c, out, status, code)
		}
		return out
	}
	grant := func(id uuid.UUID, apps, role string) map[string]any {
		t.Helper()
		c, out := call("PUT", "/api/v1/members/"+id.String()+"/apps", fmt.Sprintf(`{"apps":%s,"ias_role":%q}`, apps, role))
		if c != 200 {
			t.Fatalf("ubah akses: %d %v", c, out)
		}
		return out
	}
	calls := func(what string, want ...string) {
		t.Helper()
		if got := fake.take(); !slices.Equal(got, want) {
			t.Fatalf("%s: panggilan %q, mau %q", what, got, want)
		}
	}
	// Pengiriman di latar belakang: tunggu sampai jumlah panggilannya cukup.
	wait := func(what string, want ...string) {
		t.Helper()
		var got []string
		for range 100 {
			if got = append(got, fake.take()...); len(got) >= len(want) {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Fatalf("%s: panggilan %q, mau %q", what, got, want)
		}
	}
	member := func(id uuid.UUID) directory.Member {
		t.Helper()
		m, err := dir.Member(ctx, co.ID, id)
		must(err)
		return m
	}
	both := `["hr","ias"]`

	// Belum diatur: tersimpan, tertunda, dengan alasan.
	roles(503, "HR-IAS-001")
	if m := grant(user, both, "staff"); m["ias_sync_pending"] != true || !strings.Contains(m["ias_sync_error"].(string), "belum diatur") {
		t.Fatalf("belum diatur: %v", m)
	}
	_, err = store.Save(ctx, co.ID, ownerID, ias.CredentialInput{BaseURL: srv.URL, KeyID: "sk_t", Secret: "ss_t"})
	must(err)
	if out := roles(200, ""); fmt.Sprint(out["items"]) != "[map[key:admin] map[key:staff]]" {
		t.Fatalf("daftar peran: %v", out)
	}
	fake.set("403 insufficient_scope")
	roles(424, "HR-IAS-008")
	fake.set("")

	// Izin peran IAS: diteruskan apa adanya, tercatat di log HR, hanya untuk pemegang app_access.
	const permURI = "/api/v1/integration/ias/role-permissions"
	if c, out := call("GET", permURI, ""); c != 200 || !strings.Contains(fmt.Sprint(out), "acts:v") {
		t.Fatalf("baca izin peran: %d %v", c, out)
	}
	if c, out := call("PUT", permURI+"/staff", `{"permissions":[{"module":"audit","action":"view"}]}`); c != 204 {
		t.Fatalf("ubah izin peran: %d %v", c, out)
	}
	calls("izin peran", `PERMS /staff {"permissions":[{"module":"audit","action":"view"}]}`)
	var logged int
	must(owner.QueryRow(ctx, `SELECT count(*) FROM activity_log WHERE company_id = $1 AND action = 'integration.ias.role_permissions' AND actor_account_id = $2`, co.ID, ownerID).Scan(&logged))
	if logged != 1 {
		t.Fatalf("log izin peran: %d", logged)
	}
	if c, _ := call("PUT", permURI+"/staff", `{}`); c != 400 {
		t.Fatalf("tanpa daftar izin: %d", c)
	}
	ownerTok := tok
	tok = login("user").AccessToken // admin_hr tidak punya app_access
	for _, m := range []string{"GET", "PUT"} {
		u := permURI
		if m == "PUT" {
			u += "/staff"
		}
		if c, _ := call(m, u, `{"permissions":[]}`); c != 403 {
			t.Fatalf("%s tanpa app_access: %d", m, c)
		}
	}
	tok = ownerTok
	calls("ditolak tidak sampai ke IAS")

	// Worker mengirim yang tertunda, sekali; perusahaan lain tidak menyentuhnya.
	syncer.Run(ctx, lain.ID, uuid.Nil)
	calls("perusahaan lain")
	syncer.Run(ctx, co.ID, uuid.Nil)
	syncer.Run(ctx, co.ID, uuid.Nil)
	calls("worker", "PUT staff")
	if m := member(user); m.IASSyncPending || m.IASSyncError != "" {
		t.Fatalf("setelah terkirim: %+v", m)
	}

	// IAS mati atau menolak: tetap tertunda, lalu worker berhasil.
	fake.set("503 server_error")
	if m := grant(user, both, "admin"); m["ias_sync_pending"] != true || m["ias_role"] != "admin" {
		t.Fatalf("IAS mati: %v", m)
	}
	fake.set("")
	syncer.Run(ctx, co.ID, uuid.Nil)
	calls("pulih", "PUT admin")

	// Owner di IAS: pemberian akses selesai dengan keterangan, pencabutan tetap diulang sampai IAS menerimanya.
	fake.set("403 owner_protected")
	if m := grant(user, both, "staff"); m["ias_sync_pending"] != nil || !strings.Contains(fmt.Sprint(m["ias_sync_error"]), "pemilik") {
		t.Fatalf("owner IAS: %v", m)
	}
	if m := grant(user, `["hr"]`, ""); m["ias_sync_pending"] != true {
		t.Fatalf("cabut owner IAS: %v", m)
	}
	fake.set("")
	syncer.Run(ctx, co.ID, uuid.Nil)
	if m := member(user); m.IASSyncPending || m.IASSyncError != "" {
		t.Fatalf("cabut setelah diturunkan: %+v", m)
	}
	calls("cabut", "DELETE")
	if c, _ := call("PUT", "/api/v1/members/"+user.String()+"/apps", `{"apps":["ias"],"ias_role":"Owner"}`); c != 400 {
		t.Fatalf("peran owner IAS harus ditolak: %d", c)
	}

	t.Run("perubahan saat pengiriman berjalan", func(t *testing.T) {
		apps := directory.AppsInput{Apps: []string{"hr", "ias"}, IASRole: "staff"}
		_, err := dir.SetMemberApps(ctx, co.ID, ownerID, user, apps)
		must(err)
		hold := make(chan struct{})
		fake.mu.Lock()
		fake.hold, fake.began = hold, make(chan struct{}, 4)
		fake.mu.Unlock()
		done := make(chan struct{}, 2)
		go func() { syncer.Run(ctx, co.ID, user); done <- struct{}{} }()
		<-fake.began
		apps.IASRole = "admin"
		_, err = dir.SetMemberApps(ctx, co.ID, ownerID, user, apps)
		must(err)
		fake.mu.Lock()
		fake.hold = nil
		fake.mu.Unlock()
		// Pengirim kedua (worker) mulai saat yang pertama belum selesai: harus menunggu, bukan mendahului.
		go func() { syncer.Run(ctx, co.ID, uuid.Nil); done <- struct{}{} }()
		time.Sleep(200 * time.Millisecond)
		calls("sebelum yang pertama selesai")
		close(hold)
		<-done
		<-done
		calls("berurutan", "PUT staff", "PUT admin")
		if m := member(user); m.IASSyncPending || m.IASRole != "admin" {
			t.Fatalf("akhir: %+v", m)
		}

		// Tanpa pengirim kedua, perubahan di tengah jalan tetap tertunda.
		hold = make(chan struct{})
		fake.mu.Lock()
		fake.hold = hold
		fake.mu.Unlock()
		apps.IASRole = "staff"
		_, err = dir.SetMemberApps(ctx, co.ID, ownerID, user, apps)
		must(err)
		go func() { syncer.Run(ctx, co.ID, user); done <- struct{}{} }()
		<-fake.began
		_, err = dir.SetMemberApps(ctx, co.ID, ownerID, user, directory.AppsInput{Apps: []string{"hr"}})
		must(err)
		fake.mu.Lock()
		fake.hold = nil
		fake.mu.Unlock()
		close(hold)
		<-done
		if m := member(user); !m.IASSyncPending {
			t.Fatal("pencabutan dianggap terkirim")
		}
		syncer.Run(ctx, co.ID, uuid.Nil)
		calls("menyusul", "PUT staff", "DELETE")
	})

	t.Run("email belum terverifikasi", func(t *testing.T) {
		id := add("baru")
		_, err := owner.Exec(ctx, `UPDATE accounts SET email_verified_at = NULL WHERE id = $1`, id)
		must(err)
		if m := grant(id, both, "staff"); m["ias_sync_pending"] != true || !strings.Contains(m["ias_sync_error"].(string), "diverifikasi") {
			t.Fatalf("respons: %v", m)
		}
		calls("belum terverifikasi")
		if c, out := call("POST", "/api/v1/members/"+id.String()+"/verify-email", ""); c != 200 {
			t.Fatalf("verifikasi: %d %v", c, out)
		}
		wait("setelah diverifikasi", "PUT staff")
	})

	t.Run("karyawan nonaktif", func(t *testing.T) {
		for i, how := range []string{"tertaut", "email sama", "lewat ubah data"} {
			n := fmt.Sprintf("kar%d", i)
			id := add(n)
			e, err := emp.Create(ctx, co.ID, ownerID, employee.EmployeeInput{EmployeeNo: n + sfx, Name: n, Email: mail(n)})
			must(err)
			if how == "tertaut" {
				_, err = owner.Exec(ctx, `UPDATE employees SET account_id = $2, email = NULL WHERE id = $1`, e.ID, id)
				must(err)
			}
			grant(id, both, "staff")
			calls("beri", "PUT staff")
			c, out := 0, map[string]any{}
			if how == "lewat ubah data" {
				c, out = call("PUT", "/api/v1/employees/"+e.ID.String(), fmt.Sprintf(`{"employee_no":%q,"name":%q,"email":%q,"status":"inactive"}`, n+sfx, n, mail(n)))
			} else {
				c, out = call("DELETE", "/api/v1/employees/"+e.ID.String(), "")
			}
			if c != 200 {
				t.Fatalf("%s: %d %v", how, c, out)
			}
			wait(how, "DELETE")
			if m := member(id); !slices.Equal(m.Apps, []string{"hr"}) || m.IASRole != "" {
				t.Fatalf("%s: akses hr harus tetap, ias hilang: %+v", how, m)
			}
		}
	})

	t.Run("hapus karyawan permanen", func(t *testing.T) {
		count := func(q string, args ...any) (n int) {
			t.Helper()
			must(owner.QueryRow(ctx, q, args...).Scan(&n))
			return
		}
		exec := func(q string, args ...any) {
			t.Helper()
			_, err := owner.Exec(ctx, q, args...)
			must(err)
		}
		errCode := func(out map[string]any) string {
			e, _ := out["error"].(map[string]any)
			return fmt.Sprint(e["code"])
		}
		id := add("hapus")
		e, err := emp.Create(ctx, co.ID, ownerID, employee.EmployeeInput{EmployeeNo: "H" + sfx, Name: "Hapus", Email: mail("hapus")})
		must(err)
		lainnya, err := emp.Create(ctx, co.ID, ownerID, employee.EmployeeInput{EmployeeNo: "L" + sfx, Name: "Lainnya"})
		must(err)
		uri := "/api/v1/employees/" + e.ID.String() + "/permanent"
		grant(id, both, "staff")
		calls("beri", "PUT staff")

		// Payroll final (dua karyawan) dan draft yang memuat keduanya.
		run := func(period, status string) (runID uuid.UUID) {
			t.Helper()
			must(owner.QueryRow(ctx, `INSERT INTO payroll_runs (company_id, period, run_no, status, gross_total, net_total, calculated_at) VALUES ($1,$2,'RUN-001',$3,300,300,now()) RETURNING id`, co.ID, period, status).Scan(&runID))
			for i, x := range []uuid.UUID{e.ID, lainnya.ID} {
				exec(`INSERT INTO payroll_items (company_id, run_id, employee_id, employee_name, earnings_total, net_pay, breakdown) VALUES ($1,$2,$3,'Nama Asli',$4,$4,$5)`,
					co.ID, runID, x, 100*(i+1), `[{"code":"GP","name":"Gaji","kind":"earning","amount":1},{"code":"RMB","name":"Reimbursement","kind":"reimbursement","amount":2,"note":"rahasia"}]`)
			}
			return
		}
		final, draft := run("2026-01", "finalized"), run("2026-02", "draft")
		exec(`INSERT INTO attendance_records (company_id, employee_id, date) VALUES ($1,$2,'2026-01-05')`, co.ID, e.ID)

		// Menjadi penyetuju alur: ditolak, tanpa perubahan apa pun.
		exec(`INSERT INTO approval_flow_steps (company_id, request_type, step_no, approver_kind, approver_account_id) VALUES ($1,'leave',1,'account',$2)`, co.ID, id)
		if c, out := call("DELETE", uri, ""); c != 409 || errCode(out) != "HR-EMP-009" {
			t.Fatalf("penyetuju: %d %v", c, out)
		}
		exec(`DELETE FROM approval_flow_steps WHERE company_id=$1`, co.ID)
		calls("ditolak tidak sampai ke IAS")

		// Bukan pemegang izin, dan pemilik tidak bisa dihapus.
		tok = login("user").AccessToken
		milikOwner, err := emp.Create(ctx, co.ID, ownerID, employee.EmployeeInput{EmployeeNo: "O" + sfx, Name: "Pemilik", Email: mail("pemilik")})
		must(err)
		if c, out := call("DELETE", "/api/v1/employees/"+milikOwner.ID.String()+"/permanent", ""); c != 403 || errCode(out) != "HR-EMP-007" {
			t.Fatalf("pemilik: %d %v", c, out)
		}
		tok = ownerTok
		if c, out := call("DELETE", "/api/v1/employees/"+milikOwner.ID.String()+"/permanent", ""); c != 403 || errCode(out) != "HR-EMP-011" {
			t.Fatalf("diri sendiri: %d %v", c, out)
		}

		// IAS mati: hanya dinonaktifkan, datanya masih ada, dan bisa diulang.
		fake.set("503 server_error")
		if c, out := call("DELETE", uri, ""); c != 424 || errCode(out) != "HR-EMP-010" {
			t.Fatalf("IAS mati: %d %v", c, out)
		}
		if n := count(`SELECT count(*) FROM employees WHERE id=$1 AND status='inactive'`, e.ID); n != 1 {
			t.Fatal("karyawan harus tetap ada dan nonaktif")
		}
		fake.set("")

		if c, out := call("GET", uri, ""); c != 200 || out["final_payslips"] != 1.0 {
			t.Fatalf("akibat: %d %v", c, out)
		}
		if c, out := call("DELETE", uri, ""); c != 204 {
			t.Fatalf("hapus: %d %v", c, out)
		}
		calls("hapus", "DELETE")
		for what, n := range map[string]int{
			"karyawan": count(`SELECT count(*) FROM employees WHERE id=$1`, e.ID),
			"akun":     count(`SELECT count(*) FROM accounts WHERE id=$1`, id),
			"presensi": count(`SELECT count(*) FROM attendance_records WHERE employee_id=$1`, e.ID),
			"draft":    count(`SELECT count(*) FROM payroll_items WHERE run_id=$1`, draft),
			"identitas di payroll": count(`SELECT count(*) FROM payroll_items WHERE run_id=$1 AND employee_id IS NULL
				AND (employee_name<>'Karyawan dihapus' OR breakdown::text LIKE '%rahasia%')`, final),
		} {
			if n != 0 {
				t.Errorf("%s masih tersisa: %d", what, n)
			}
		}
		// Angka payroll final utuh dan masih bisa dibaca (jurnal balik memakai rincian yang sama).
		pay := payroll.New(app, emp, nil, nil, nil)
		d, err := pay.GetRun(ctx, co.ID, final)
		must(err)
		var total int64
		for _, it := range d.Items {
			total += it.EarningsTotal
		}
		if len(d.Items) != 2 || total != 300 || len(d.Items[0].Breakdown) != 2 || d.Items[0].Breakdown[1].Amount != 2 {
			t.Fatalf("payroll final: %+v", d.Items)
		}
		if _, err := pay.ReportPPh21(ctx, co.ID, "2026"); err != nil {
			t.Fatalf("rekap pph: %v", err)
		}
		if a1, err := pay.ListA1(ctx, co.ID, "2026"); err != nil || len(a1) != 1 {
			t.Fatalf("A1: %d %v", len(a1), err)
		}
		if b, err := pay.BankTransfer(ctx, co.ID, final); err != nil || b.Total != 300 {
			t.Fatalf("transfer bank: %+v %v", b, err)
		}

		// Akun yang juga dipakai perusahaan lain hanya dikeluarkan dari perusahaan ini.
		dua := add("dua")
		_, err = dir.CreateMember(ctx, lain.ID, ownerID, directory.MemberInput{Email: mail("dua"), Name: "dua", Password: pass, Role: "admin_hr"})
		must(err)
		e2, err := emp.Create(ctx, co.ID, ownerID, employee.EmployeeInput{EmployeeNo: "D" + sfx, Name: "Dua", Email: mail("dua")})
		must(err)
		if c, out := call("DELETE", "/api/v1/employees/"+e2.ID.String()+"/permanent", ""); c != 204 {
			t.Fatalf("hapus dua: %d %v", c, out)
		}
		if n := count(`SELECT count(*) FROM company_members WHERE account_id=$1`, dua); n != 1 {
			t.Fatalf("keanggotaan perusahaan lain: %d", n)
		}
		calls("tanpa akses IAS")
	})

	// Sesi yang pernah membuka IAS (tandanya diisi penukaran kode OIDC; diuji di internal/auth).
	mark := func(p auth.TokenPair) (sid uuid.UUID) {
		t.Helper()
		must(owner.QueryRow(ctx, `UPDATE auth_sessions SET ias_company_id = $2 WHERE account_id = $1 AND created_at = (SELECT max(created_at) FROM auth_sessions WHERE account_id = $1) RETURNING id`,
			p.Account.ID, co.ID).Scan(&sid))
		return
	}
	state := func(sid uuid.UUID) (marked, waiting bool) {
		t.Helper()
		must(owner.QueryRow(ctx, `SELECT ias_company_id IS NOT NULL, ias_logout_at IS NOT NULL FROM auth_sessions WHERE id = $1`, sid).Scan(&marked, &waiting))
		return
	}

	t.Run("logout", func(t *testing.T) {
		biasa := login("user") // tidak pernah membuka IAS
		must(authSvc.Logout(ctx, biasa.RefreshToken, false))
		p := login("user")
		sid := mark(p)
		must(authSvc.Logout(ctx, p.RefreshToken, false))
		wait("logout", "LOGOUT "+sid.String())
		time.Sleep(50 * time.Millisecond)
		if m, _ := state(sid); m {
			t.Fatal("tanda harus terhapus setelah IAS menjawab")
		}
		sid = mark(login("user"))
		must(authSvc.RevokeSession(ctx, user, sid))
		wait("cabut perangkat", "LOGOUT "+sid.String())

		fake.set("503 server_error")
		p = login("user")
		sid = mark(p)
		must(authSvc.Logout(ctx, p.RefreshToken, false)) // HR tetap keluar
		if _, err := authSvc.Refresh(ctx, p.RefreshToken); err == nil {
			t.Fatal("sesi HR masih hidup")
		}
		syncer.Run(ctx, co.ID, uuid.Nil)
		if m, _ := state(sid); !m {
			t.Fatal("tanda hilang padahal IAS mati")
		}
		fake.set("")
		syncer.Run(ctx, co.ID, uuid.Nil)
		calls("worker mengulang", "LOGOUT "+sid.String())
		syncer.Run(ctx, co.ID, uuid.Nil)
		calls("tidak dikirim dua kali")
	})

	t.Run("ganti sandi", func(t *testing.T) {
		lama := mark(login("user"))
		kini := mark(login("user"))
		must(authSvc.ChangePassword(ctx, auth.Principal{AccountID: user, SessionID: kini}, auth.PasswordInput{CurrentPassword: pass, NewPassword: pass}))
		wait("ganti sendiri", "LOGOUT "+lama.String(), "LOGOUT ")
		time.Sleep(50 * time.Millisecond)
		if m, w := state(kini); !m || w {
			t.Fatalf("sesi sekarang harus tetap bertanda dan tidak tertunda: %v %v", m, w)
		}
		// Permintaan yang lebih baru saat pengiriman berjalan tetap tertunda.
		_, err := owner.Exec(ctx, `UPDATE auth_sessions SET ias_logout_at = now() WHERE id = $1`, kini)
		must(err)
		hold := make(chan struct{})
		fake.mu.Lock()
		fake.hold = hold
		fake.mu.Unlock()
		done := make(chan struct{})
		go func() { syncer.Run(ctx, co.ID, uuid.Nil); close(done) }()
		<-fake.began
		_, err = owner.Exec(ctx, `UPDATE auth_sessions SET ias_logout_at = now() WHERE id = $1`, kini)
		must(err)
		fake.mu.Lock()
		fake.hold = nil
		fake.mu.Unlock()
		close(hold)
		<-done
		if _, w := state(kini); !w {
			t.Fatal("logout kedua dianggap terkirim")
		}
		calls("logout pertama", "LOGOUT ")

		if c, out := call("PUT", "/api/v1/members/"+user.String()+"/password", `{"password":"`+pass+`"}`); c != 200 {
			t.Fatalf("ganti oleh admin: %d %v", c, out)
		}
		wait("ganti oleh admin", "LOGOUT "+kini.String())
	})
}
