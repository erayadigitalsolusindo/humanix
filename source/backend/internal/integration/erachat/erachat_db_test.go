package erachat

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/employee"
)

// Hanya karyawan aktif perusahaan itu yang dikirim, tanpa data pribadi; link dan status memakai EraChat tiruan.
func TestErachatDB(t *testing.T) {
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

	var org, co, empty, acc uuid.UUID
	must(owner.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('Chat Org') RETURNING id`).Scan(&org))
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, org)
	must(owner.QueryRow(ctx, `INSERT INTO companies (organization_id, name) VALUES ($1,'Chat Co') RETURNING id`, org).Scan(&co))
	must(owner.QueryRow(ctx, `INSERT INTO companies (organization_id, name) VALUES ($1,'Kosong') RETURNING id`, org).Scan(&empty))
	must(owner.QueryRow(ctx, `INSERT INTO accounts (email, name) VALUES ($1,'A') RETURNING id`, uuid.NewString()+"@chat.test").Scan(&acc))
	defer owner.Exec(ctx, `DELETE FROM accounts WHERE id=$1`, acc)
	var budi uuid.UUID
	must(db.WithCompany(ctx, app, co, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, name, nik, phone, account_id) VALUES ($1,'1',$2,'3301','0812',$3) RETURNING id`,
			co, strings.Repeat("é", 250), acc).Scan(&budi); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO employees (company_id, employee_no, name, status) VALUES ($1,'2','Keluar','inactive')`, co)
		return err
	}))

	const secret = "rahasia"
	var last string
	status, answer, unlinked := 204, "", false // unlinked: GET tautan menjawab 404
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+secret {
			t.Error("secret tidak dikirim")
		}
		var body json.RawMessage
		_ = json.NewDecoder(r.Body).Decode(&body)
		last = r.Method + " " + r.URL.Path + " " + string(body)
		if unlinked && r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/link") {
			w.WriteHeader(404)
			_, _ = w.Write([]byte(`{"error":{"code":"not_found"}}`))
			return
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(answer))
	}))
	defer srv.Close()
	s := New(app, employee.New(app), srv.URL, secret, "https://hr.test/")
	base := "/api/v1/bot-api/companies/" + co.String() + "/people"

	must(s.Sync(ctx, co))
	want := `PUT ` + base + ` {"name":"Chat Co","people":[{"id":"` + budi.String() + `","name":"` + strings.Repeat("é", 200) + `","position":"","department":""}]}`
	if last != want {
		t.Fatalf("sync: %s", last)
	}
	must(s.Sync(ctx, empty))
	if !strings.HasSuffix(last, `"people":[]}`) {
		t.Fatalf("perusahaan kosong: %s", last)
	}

	status, answer = 201, `{"code":"abc"}`
	url, err := s.Link(ctx, co, acc, budi)
	must(err)
	if url != srv.URL+"/#hubungkan=abc" || !strings.HasPrefix(last, "POST "+base+"/"+budi.String()+"/link ") {
		t.Fatalf("link: %s / %s", url, last)
	}

	status, answer = 404, `{"error":{"code":"not_found"}}`
	if st, err := s.Status(ctx, co, budi); err != nil || !st.Enabled || st.Linked {
		t.Fatalf("belum terhubung: %+v %v", st, err)
	}
	answer = `<html>404</html>`
	if _, err := s.Status(ctx, co, budi); err == nil {
		t.Fatal("alamat EraChat yang salah tidak boleh terbaca sebagai belum terhubung")
	}
	status, answer = 200, `{"username":"budi","display_name":"Budi","linked_at":"2026-12-26T00:00:00Z"}`
	if st, err := s.Status(ctx, co, budi); err != nil || !st.Linked || st.Username != "budi" {
		t.Fatalf("terhubung: %+v %v", st, err)
	}
	if _, err := s.Invite(ctx, co, acc, budi); !errors.Is(err, errLinked) || strings.HasPrefix(last, "POST") {
		t.Fatalf("undangan tidak boleh menggantikan akun yang terhubung: %v %s", err, last)
	}
	status, answer = 201, `{"pass":"izin"}`
	if pass, err := s.PanelPass(ctx, co, budi, "k"); err != nil || pass != "izin" || last != "POST "+base+"/"+budi.String()+`/panel {"key":"k"}` {
		t.Fatalf("masuk otomatis: %q %v %s", pass, err, last)
	}
	status, answer = 404, `{"error":{"code":"not_found"}}`
	if _, err := s.PanelPass(ctx, co, budi, "k"); !errors.Is(err, errNoAccount) {
		t.Fatalf("masuk otomatis tanpa tautan: %v", err)
	}
	status, answer = 204, ""
	must(s.Unlink(ctx, co, acc, budi))
	// Undangan: belum terhubung, jadi GET 404 lalu POST dengan email sebagai isian awal.
	must(db.WithCompany(ctx, app, co, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE employees SET email='Budi@PT.test' WHERE id=$1`, budi)
		return err
	}))
	unlinked = true
	status, answer = 201, `{"code":"und"}`
	if url, err = s.Invite(ctx, co, acc, budi); err != nil || url != srv.URL+"/#hubungkan=und" || !strings.Contains(last, `"email":"budi@pt.test"`) || !strings.Contains(last, `"invite":true`) {
		t.Fatalf("undangan: %s %v %s", url, err, last)
	}
	// Komunitas: belum ada, pemilik tanpa akun ditolak, lalu dibuat dengan nama perusahaan.
	status, answer = 404, `{"error":{"code":"not_found"}}`
	if c, err := s.Community(ctx, co, acc); err != nil || c.Exists {
		t.Fatalf("belum ada komunitas: %+v %v", c, err)
	}
	status, answer = 409, `{"error":{"code":"conflict"}}`
	if _, err := s.OwnCommunity(ctx, co, acc, budi); !errors.Is(err, errNoAccount) {
		t.Fatalf("pemilik tanpa akun: %v", err)
	}
	status, answer = 200, `{"title":"Chat Co","member_count":1,"owner_person_id":"`+budi.String()+`"}`
	c, err := s.OwnCommunity(ctx, co, acc, budi)
	if err != nil || !c.Exists || !c.Mine || c.Owner != strings.Repeat("é", 250) || last != `PUT /api/v1/bot-api/companies/`+co.String()+`/community {"person_id":"`+budi.String()+`","title":"Chat Co"}` {
		t.Fatalf("komunitas: %+v %v %s", c, err, last)
	}
	status, answer = 204, ""
	// Notifikasi: hanya yang baru, belum dibaca, dan milik karyawan; yang gagal dicoba lagi, tanpa ringkasan.
	var note uuid.UUID
	must(db.WithCompany(ctx, app, co, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO notifications (company_id, account_id, kind, title, link, read_at, created_at) VALUES
			($1,$2,'x','Sudah dibaca','/leave',now(),now()), ($1,$2,'x','Basi','/leave',NULL,now() - interval '2 days')`, co, acc); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO notifications (company_id, account_id, kind, title, body, link) VALUES ($1,$2,'x','Cuti disetujui','RAHASIA','/leave') RETURNING id`, co, acc).Scan(&note)
	}))
	status = 502
	if n, err := s.SendNotifications(ctx, co); err == nil || n != 0 {
		t.Fatalf("EraChat mati: %d %v", n, err)
	}
	status = 204
	if n, err := s.SendNotifications(ctx, co); err != nil || n != 1 {
		t.Fatalf("notifikasi: %d %v", n, err)
	}
	if want := `POST /api/v1/bot-api/companies/` + co.String() + `/messages {"messages":[{"id":"` + note.String() + `","person_id":"` + budi.String() + `","title":"Cuti disetujui","url":""}]}`; last != want { // bukan anggota dengan akses web
		t.Fatalf("notifikasi: %s", last)
	}
	must(db.WithCompany(ctx, app, co, func(tx pgx.Tx) error {
		var role uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO roles (company_id, name) VALUES ($1,'staf') RETURNING id`, co).Scan(&role); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO role_permissions (role_id, company_id, module, action) VALUES ($1,$2,'web','view')`, role, co); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id) VALUES ($1,$2,$3)`, co, acc, role); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO notifications (company_id, account_id, kind, title, link) VALUES ($1,$2,'x','Lagi','/leave')`, co, acc)
		return err
	}))
	if n, err := s.SendNotifications(ctx, co); err != nil || n != 1 || !strings.Contains(last, `"url":"https://hr.test/leave"`) {
		t.Fatalf("tautan web: %d %v %s", n, err, last)
	}
	if n, err := s.SendNotifications(ctx, co); err != nil || n != 0 {
		t.Fatalf("dikirim dua kali: %d %v", n, err)
	}
	var logs int
	must(owner.QueryRow(ctx, `SELECT count(*) FROM activity_log WHERE company_id=$1 AND action LIKE 'erachat.%'`, co).Scan(&logs))
	if logs != 4 {
		t.Fatalf("activity_log: %d", logs)
	}
}

// Undangan massal: yang terhubung, nonaktif, dan milik perusahaan lain tidak mendapat link; satu kegagalan tidak menggagalkan sisanya.
func TestInviteManyDB(t *testing.T) {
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

	var org, co, other, acc uuid.UUID
	must(owner.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('Undangan Org') RETURNING id`).Scan(&org))
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, org)
	must(owner.QueryRow(ctx, `INSERT INTO companies (organization_id, name) VALUES ($1,'A') RETURNING id`, org).Scan(&co))
	must(owner.QueryRow(ctx, `INSERT INTO companies (organization_id, name) VALUES ($1,'B') RETURNING id`, org).Scan(&other))
	must(owner.QueryRow(ctx, `INSERT INTO accounts (email, name) VALUES ($1,'A') RETURNING id`, uuid.NewString()+"@chat.test").Scan(&acc))
	defer owner.Exec(ctx, `DELETE FROM accounts WHERE id=$1`, acc)
	add := func(company uuid.UUID, no, name, status string) (id uuid.UUID) {
		must(db.WithCompany(ctx, app, company, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, name, status) VALUES ($1,$2,$3,$4) RETURNING id`, company, no, name, status).Scan(&id)
		}))
		return id
	}
	ani, budi, rusak := add(co, "1", "Ani", "active"), add(co, "2", "Budi", "active"), add(co, "3", "Rusak", "active")
	keluar, asing := add(co, "4", "Keluar", "inactive"), add(other, "1", "Asing", "active")

	down := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, has := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, "/api/v1/bot-api/companies/"+co.String()+"/people/"), "/link")
		switch {
		case down || has && id == rusak.String():
			w.WriteHeader(500)
		case strings.HasSuffix(r.URL.Path, "/links"):
			_, _ = w.Write([]byte(`{"person_ids":["` + budi.String() + `"]}`))
		case r.Method == http.MethodGet && id == budi.String():
			_, _ = w.Write([]byte(`{"username":"budi"}`))
		case r.Method == http.MethodGet:
			w.WriteHeader(404)
			_, _ = w.Write([]byte(`{"error":{"code":"not_found"}}`))
		case r.Method == http.MethodPost && id == ani.String():
			_, _ = w.Write([]byte(`{"code":"kode-ani"}`))
		default:
			t.Errorf("tidak boleh dipanggil: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()
	s := New(app, employee.New(app), srv.URL, "rahasia", "https://hr.test")

	u, err := s.Unlinked(ctx, co)
	must(err)
	if u.Linked != 1 || len(u.Items) != 2 || u.Items[0].Name != "Ani" || u.Items[1].Name != "Rusak" {
		t.Fatalf("belum terhubung: %+v", u)
	}

	got, err := s.InviteMany(ctx, co, acc, []uuid.UUID{rusak, ani, budi, keluar, asing})
	must(err)
	want := []Invited{{rusak, "failed", ""}, {ani, "created", srv.URL + "/#hubungkan=kode-ani"}, {budi, "linked", ""}, {keluar, "not_found", ""}, {asing, "not_found", ""}}
	if !slices.Equal(got, want) {
		t.Fatalf("undangan: %+v", got)
	}
	var logs int
	must(owner.QueryRow(ctx, `SELECT count(*) FROM activity_log WHERE company_id=$1 AND action='erachat.invite' AND entity_id=$2 AND actor_account_id=$3`, co, ani.String(), acc).Scan(&logs))
	if logs != 1 {
		t.Fatalf("log undangan: %d", logs)
	}
	must(owner.QueryRow(ctx, `SELECT count(*) FROM activity_log WHERE company_id = ANY($1) AND action='erachat.invite'`, []uuid.UUID{co, other}).Scan(&logs))
	if logs != 1 {
		t.Fatalf("hanya link yang dibuat yang dicatat: %d", logs)
	}

	down = true
	if _, err := s.InviteMany(ctx, co, acc, []uuid.UUID{ani, rusak}); err == nil {
		t.Fatal("EraChat mati harus terlihat sebagai galat")
	}
}

// Buatkan akun: hanya karyawan aktif perusahaan sendiri, kata sandinya diteruskan sekali dan tidak pernah tercatat.
func TestCreateAccountDB(t *testing.T) {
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

	var org, co, other, acc uuid.UUID
	must(owner.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('Akun Org') RETURNING id`).Scan(&org))
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, org)
	must(owner.QueryRow(ctx, `INSERT INTO companies (organization_id, name) VALUES ($1,'Akun Co') RETURNING id`, org).Scan(&co))
	must(owner.QueryRow(ctx, `INSERT INTO companies (organization_id, name) VALUES ($1,'Lain') RETURNING id`, org).Scan(&other))
	must(owner.QueryRow(ctx, `INSERT INTO accounts (email, name) VALUES ($1,'A') RETURNING id`, uuid.NewString()+"@chat.test").Scan(&acc))
	defer owner.Exec(ctx, `DELETE FROM accounts WHERE id=$1`, acc)
	add := func(company uuid.UUID, status string) (id uuid.UUID) {
		must(db.WithCompany(ctx, app, company, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, name, status) VALUES ($1,$2,'Budi',$2) RETURNING id`, company, status).Scan(&id)
		}))
		return id
	}
	budi, gone, stranger := add(co, "active"), add(co, "inactive"), add(other, "active")

	calls, last, status, answer := 0, "", 201, `{"username":"budi","password":"abcd-efgh-jkmn","expires_at":"2030-01-01T00:00:00Z"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body json.RawMessage
		_ = json.NewDecoder(r.Body).Decode(&body)
		calls, last = calls+1, r.Method+" "+r.URL.Path+" "+string(body)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(answer))
	}))
	defer srv.Close()
	s := New(app, employee.New(app), srv.URL, "rahasia", "https://hr.test")

	for name, id := range map[string]uuid.UUID{"nonaktif": gone, "perusahaan lain": stranger, "tidak ada": uuid.New()} {
		if _, err := s.CreateAccount(ctx, co, acc, id, "budi", "b@x.test"); !errors.Is(err, employee.ErrNotLinked) || calls != 0 {
			t.Fatalf("%s: %v, %d panggilan", name, err, calls)
		}
	}
	got, err := s.CreateAccount(ctx, co, acc, budi, "budi", "b@x.test")
	if err != nil || got.Password != "abcd-efgh-jkmn" || got.Username != "budi" || got.ExpiresAt.Year() != 2030 {
		t.Fatalf("dibuat: %+v %v", got, err)
	}
	if want := `POST /api/v1/bot-api/companies/` + co.String() + `/people/` + budi.String() + `/account {"company_name":"Akun Co","department":"","email":"b@x.test","name":"Budi","position":"","username":"budi"}`; last != want {
		t.Fatalf("permintaan: %s", last)
	}
	for code, want := range map[string]error{"taken": errTaken, "linked": errLinked} {
		status, answer = 409, `{"error":{"code":"`+code+`"}}`
		if _, err := s.CreateAccount(ctx, co, acc, budi, "budi", "b@x.test"); !errors.Is(err, want) {
			t.Fatalf("%s: %v", code, err)
		}
	}
	must(db.WithCompany(ctx, app, co, func(tx pgx.Tx) error {
		var n int
		var all string
		if err := tx.QueryRow(ctx, `SELECT count(*), string_agg(a::text, ' ') FROM activity_log a WHERE company_id=$1`, co).Scan(&n, &all); err != nil {
			return err
		}
		if n != 1 || !strings.Contains(all, "erachat.account") || !strings.Contains(all, budi.String()) || strings.Contains(all, "abcd-efgh") {
			t.Errorf("log aktivitas: %d %s", n, all)
		}
		return nil
	}))
	status, answer = 200, `{"username":"budi","display_name":"Budi","linked_at":"2026-12-26T00:00:00Z","temp_password_until":"2030-01-01T00:00:00Z"}`
	if st, err := s.Status(ctx, co, budi); err != nil || !st.Linked || st.TempUntil == nil {
		t.Fatalf("status menunggu: %+v %v", st, err)
	}
}
