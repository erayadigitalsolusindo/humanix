package ias_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/brand"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/directory"
	"eraya-hr/backend/internal/integration/ias"
)

// Whitelabel disimpan sekali di HR, dibaca tanpa login, dan dikirim ke IAS.
func TestBrandDB(t *testing.T) {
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
	defer owner.Exec(ctx, `DELETE FROM app_brand; INSERT INTO app_brand DEFAULT VALUES`) //nolint:errcheck

	const hrSecret = "rahasia-hr-minimal-32-karakter-ya"
	var got []map[string]any
	down := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.Method != "PUT" || r.URL.Path != "/api/v1/hr/brand" || ias.Sign(hrSecret, r.Header.Get("X-Siak-Timestamp"), r.Method, r.URL.RequestURI(), body) != r.Header.Get("X-Siak-Signature") {
			http.Error(w, `{"error":"invalid_credentials"}`, 401)
			return
		}
		if down {
			http.Error(w, `{"error":"server_error"}`, 503)
			return
		}
		var in map[string]any
		_ = json.Unmarshal(body, &in)
		got = append(got, in)
		w.WriteHeader(204)
	}))
	defer srv.Close()

	key := []byte("0123456789abcdef0123456789abcdef")
	store := ias.NewStore(app, key, ias.Config{})
	syncer := ias.NewSyncer(app, store, "https://hr.test")
	dir, authSvc := directory.New(app), auth.New(app, key, time.Hour, 24*time.Hour)
	h := directory.NewHandler(dir, authSvc)
	h.SetIASBrand(syncer)
	router := chi.NewRouter()
	h.Routes(router)
	auth.NewHandler(authSvc, auth.NewSSO(auth.SSOConfig{}, "")).Routes(router)

	const pass = "Rahasia123!"
	sfx := uuid.NewString()[:8]
	mail := func(n string) string { return n + "-" + sfx + "@brand.test" }
	defer owner.Exec(ctx, `DELETE FROM accounts WHERE email LIKE $1`, "%-"+sfx+"@brand.test") //nolint:errcheck
	var first uuid.UUID
	for _, n := range []string{"utama", "lain"} {
		co, err := dir.Bootstrap(ctx, directory.BootstrapInput{Email: mail(n), Name: n, Password: pass, Company: n})
		must(err)
		defer owner.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, co.OrganizationID) //nolint:errcheck
		if n == "utama" {                                                                   // organisasi pertama instalasi, walau database uji sudah berisi
			first = co.ID
			_, err = owner.Exec(ctx, `UPDATE organizations SET created_at = '2000-01-01' WHERE id = $1`, co.OrganizationID)
			must(err)
		}
	}
	call := func(who, method, path, body string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if who != "" {
			p, err := authSvc.LoginChannel(ctx, mail(who), pass, "", auth.ChannelWeb)
			must(err)
			r.Header.Set("Authorization", "Bearer "+p.AccessToken)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: %d %s, mau %d", method, path, w.Code, w.Body, want)
		}
		return w.Body.String()
	}
	has := func(s string, want ...string) {
		t.Helper()
		for _, x := range want {
			if !strings.Contains(s, x) {
				t.Fatalf("%s tidak memuat %s", s, x)
			}
		}
	}

	// HR tanpa IAS: web menyembunyikan IAS, sampai kredensialnya disimpan atau environment-nya diisi.
	has(call("", "GET", "/api/v1/auth/config", "", 200), `"eraya_sso":false`)
	has(call("utama", "GET", "/api/v1/auth/me", "", 200), `"ias_enabled":false`)
	var boss uuid.UUID
	must(owner.QueryRow(ctx, `SELECT id FROM accounts WHERE email = $1`, mail("utama")).Scan(&boss))
	_, err = store.Save(ctx, first, boss, ias.CredentialInput{BaseURL: srv.URL, KeyID: "sk_x", Secret: "ss_x"})
	must(err)
	has(call("utama", "GET", "/api/v1/auth/me", "", 200), `"ias_enabled":true`)
	has(call("lain", "GET", "/api/v1/auth/me", "", 200), `"ias_enabled":false`)
	authSvc.SetIASOn(true)
	has(call("lain", "GET", "/api/v1/auth/me", "", 200), `"ias_enabled":true`)

	var pic bytes.Buffer
	must(png.Encode(&pic, image.NewNRGBA(image.Rect(0, 0, 4, 2))))
	logo := base64.StdEncoding.EncodeToString(pic.Bytes())
	full := `{"name":" RS\nContoh ","color":"#0E7C86","login_style":"hospital","whatsapp":"0812-3456-789","logo":"` + logo + `"}`
	call("", "PUT", "/api/v1/brand", full, 401)
	call("lain", "PUT", "/api/v1/brand", full, 403)
	call("lain", "GET", "/api/v1/brand/status", "", 403)
	has(call("utama", "PUT", "/api/v1/brand", `{"color":"merah","login_style":"x","email":"x","terms_url":"javascript:alert(1)","favicon":"`+base64.StdEncoding.EncodeToString([]byte("<svg/>"))+`"}`, 400),
		`"color"`, `"login_style"`, `"email"`, `"terms_url"`, `"favicon"`)

	// IAS belum dihubungkan: tersimpan dan menunggu.
	has(call("utama", "PUT", "/api/v1/brand", full, 200), `"ias_available":false`, `"ias_sync_pending":true`)
	has(call("", "GET", "/api/v1/brand", "", 200), `"RS\nContoh"`, `"#0e7c86"`, `"login_style":"hospital"`, `"628123456789"`, `/api/v1/brand/logo?v=`)
	if call("", "GET", "/api/v1/brand/logo", "", 200) != pic.String() {
		t.Fatal("logo berubah")
	}
	call("", "GET", "/api/v1/brand/favicon", "", 404)
	if n := brand.Name(ctx, app); n != "RS Contoh" {
		t.Fatalf("nama email: %q", n)
	}

	// Nama boleh dua baris; di email dan autentikator menjadi satu baris.
	has(call("utama", "PUT", "/api/v1/brand", `{"name":"a\nb\nc"}`, 400), `"name"`)
	call("utama", "PUT", "/api/v1/brand", `{"name":" RS  Contoh \n\n Semarang "}`, 200)
	has(call("", "GET", "/api/v1/brand", "", 200), `"RS Contoh\nSemarang"`)
	if n := brand.Name(ctx, app); n != "RS Contoh Semarang" {
		t.Fatalf("nama dua baris: %q", n)
	}

	// IAS mati, lalu worker menyelesaikannya sekali; logo yang tidak dikirim ulang ikut terkirim, gambar kosong = hapus.
	syncer.EnableCompanies(srv.URL, hrSecret)
	has(call("utama", "PUT", "/api/v1/brand", `{"name":"RS Dua"}`, 200), `"ias_sync_pending":true`, `"ias_sync_error":"`)
	down = false
	syncer.RunBrand(ctx)
	syncer.RunBrand(ctx)
	if len(got) != 1 || got[0]["name"] != "RS Dua" || got[0]["logo"] != logo || got[0]["favicon"] != "" {
		t.Fatalf("terkirim: %v", got)
	}
	has(call("utama", "GET", "/api/v1/brand/status", "", 200), `"ias_sync_pending":false`, `"ias_sync_error":null`)
	has(call("utama", "PUT", "/api/v1/brand", `{"logo":""}`, 200), `"ias_sync_pending":false`)
	call("", "GET", "/api/v1/brand/logo", "", 404)
	if n := brand.Name(ctx, app); n != brand.DefaultName {
		t.Fatalf("nama bawaan: %q", n)
	}
}
