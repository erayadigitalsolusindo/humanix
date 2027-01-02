package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"eraya-hr/backend/internal/db"
)

// PIN kunci layar, batas tidak aktif, dan keluar otomatis yang tidak mengeluarkan orang dari IAS.
func TestPINAndIdleDB(t *testing.T) {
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

	var id, org, company uuid.UUID
	suffix := uuid.NewString()[:8]
	if err := owner.QueryRow(ctx, `INSERT INTO accounts (email, name) VALUES ($1, 'PIN') RETURNING id`, "pin-"+suffix+"@contoh.id").Scan(&id); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM accounts WHERE id = $1`, id)
	if err := owner.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ($1) RETURNING id`, "Org "+suffix).Scan(&org); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, org)
	if err := owner.QueryRow(ctx, `INSERT INTO companies (organization_id, name) VALUES ($1, $2) RETURNING id`, org, "PT "+suffix).Scan(&company); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM companies WHERE id = $1`, company)

	svc := New(app, []byte("test-secret-pin-0123456789012345"), time.Minute, time.Hour)
	want := func(name string, got, want error) {
		t.Helper()
		if got != want {
			t.Fatalf("%s: got %v, want %v", name, got, want)
		}
	}

	st, err := svc.Security(ctx, id)
	if err != nil || st.HasPIN || st.IdleAction != "lock" || st.IdleMinutes != 15 {
		t.Fatalf("bawaan: %+v, %v", st, err)
	}
	want("belum ada PIN", svc.VerifyPIN(ctx, id, "123456"), ErrPINNotSet)
	for _, bad := range []string{"", "12345", "1234567", "12345a"} {
		if err := svc.SetPIN(ctx, id, "", bad); !isInput(err) {
			t.Fatalf("PIN %q: got %v", bad, err)
		}
	}
	want("buat PIN", svc.SetPIN(ctx, id, "", "123456"), nil)
	want("PIN salah", svc.VerifyPIN(ctx, id, "654321"), ErrPINInvalid)
	want("ganti tanpa PIN lama", svc.SetPIN(ctx, id, "", "654321"), ErrPINInvalid)
	want("ganti PIN", svc.SetPIN(ctx, id, "123456", "654321"), nil)
	want("PIN baru", svc.VerifyPIN(ctx, id, "654321"), nil)

	for _, bad := range []struct {
		action  string
		minutes int
	}{{"lock", 4}, {"lock", 481}, {"tidur", 15}} {
		if err := svc.SetIdle(ctx, id, bad.action, bad.minutes); !isInput(err) {
			t.Fatalf("idle %v: got %v", bad, err)
		}
	}
	want("atur idle", svc.SetIdle(ctx, id, "logout", 60), nil)
	if st, err := svc.Security(ctx, id); err != nil || !st.HasPIN || st.IdleAction != "logout" || st.IdleMinutes != 60 {
		t.Fatalf("setelah diatur: %+v, %v", st, err)
	}

	if _, err := owner.Exec(ctx, `WITH r AS (INSERT INTO roles (company_id, name) VALUES ($1, 'uji') RETURNING id)
		INSERT INTO company_members (company_id, account_id, role_id) SELECT $1, $2, id FROM r`, company, id); err != nil {
		t.Fatal(err)
	}
	me := svc.Authenticate(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	access := func(sid uuid.UUID, want int) { // token akses dengan dan tanpa perusahaan
		t.Helper()
		for _, cid := range []*uuid.UUID{nil, &company} {
			tok, err := svc.issueAccess(id, cid, sid)
			if err != nil {
				t.Fatal(err)
			}
			r, w := httptest.NewRequest("GET", "/api/v1/auth/me", nil), httptest.NewRecorder()
			r.Header.Set("Authorization", "Bearer "+tok)
			if me.ServeHTTP(w, r); w.Code != want {
				t.Fatalf("token akses (perusahaan %v): status %d, mau %d: %s", cid, w.Code, want, w.Body)
			}
		}
	}
	access(uuid.New(), 401) // sesi yang tidak ada

	// Keluar otomatis: sesi yang membuka IAS tidak dicabut, tetapi refresh token-nya mati. Selain itu dicabut.
	for _, c := range []struct{ ias, idle, revoked bool }{{true, true, false}, {true, false, true}, {false, true, true}} {
		sid, refresh, err := svc.newSession(ctx, id, nil, "password")
		if err != nil {
			t.Fatal(err)
		}
		if c.ias {
			if _, err := app.Exec(ctx, `UPDATE auth_sessions SET ias_company_id = $2 WHERE id = $1`, sid, company); err != nil {
				t.Fatal(err)
			}
		}
		access(sid, 200)
		want("logout", svc.Logout(ctx, refresh, c.idle), nil)
		if c.revoked {
			access(sid, 401) // langsung, tidak menunggu token habis
		} else {
			access(sid, 200)
		}
		var revoked bool
		if err := app.QueryRow(ctx, `SELECT revoked_at IS NOT NULL FROM auth_sessions WHERE id = $1`, sid).Scan(&revoked); err != nil {
			t.Fatal(err)
		}
		if revoked != c.revoked {
			t.Fatalf("%+v: revoked = %v", c, revoked)
		}
		_, err = svc.Refresh(ctx, refresh)
		want("refresh setelah logout", err, ErrInvalidSession)
	}

	redisURL := os.Getenv("TEST_REDIS_URL")
	if redisURL == "" {
		t.Skip("TEST_REDIS_URL kosong: batas percobaan PIN dilewati")
	}
	opt, err := redis.ParseURL(redisURL)
	if err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(opt)
	defer rdb.Close()
	defer rdb.Del(ctx, "hr:pin-fail:"+id.String())
	svc.SetEmailVerifier(rdb, nil)
	for range pinMaxTries {
		want("PIN salah", svc.VerifyPIN(ctx, id, "000000"), ErrPINInvalid)
	}
	want("terkunci walau PIN benar", svc.VerifyPIN(ctx, id, "654321"), ErrPINLocked)
}
