package erachat

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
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
	status, answer := 204, ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+secret {
			t.Error("secret tidak dikirim")
		}
		var body json.RawMessage
		_ = json.NewDecoder(r.Body).Decode(&body)
		last = r.Method + " " + r.URL.Path + " " + string(body)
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
	status, answer = 204, ""
	must(s.Unlink(ctx, co, acc, budi))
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
	if logs != 2 {
		t.Fatalf("activity_log: %d", logs)
	}
}
