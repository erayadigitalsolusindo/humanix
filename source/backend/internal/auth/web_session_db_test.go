package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/crypto"
)

// Sesi web di cookie: atribut cookie, penolakan situs lain, rotasi, dua tab, logout, SSO, dan mobile yang tidak berubah.
func TestWebSessionDB(t *testing.T) {
	appDSN, ownerDSN := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_DATABASE_OWNER_URL")
	if appDSN == "" || ownerDSN == "" {
		t.Skip("TEST_DATABASE_URL / TEST_DATABASE_OWNER_URL not set")
	}
	ctx := context.Background()
	if err := db.Migrate(ctx, ownerDSN); err != nil {
		t.Fatal(err)
	}
	app, err := db.Connect(ctx, appDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	owner, err := db.Connect(ctx, ownerDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	hash, err := crypto.HashPassword("Rahasia123!")
	if err != nil {
		t.Fatal(err)
	}
	email := "web-" + uuid.NewString()[:8] + "@contoh.id"
	if _, err := owner.Exec(ctx, `INSERT INTO accounts (email, name, password_hash, email_verified_at) VALUES ($1, 'Web', $2, now())`, email, hash); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM accounts WHERE email = $1`, email)

	const web = "https://hr.contoh.id"
	var nonce string
	var idp *httptest.Server
	idp = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			id := fakeIDToken(fmt.Sprintf(`{"iss":%q,"sub":%q,"aud":"hr","exp":%d,"nonce":%q,"email":%q}`, idp.URL, email, time.Now().Add(time.Minute).Unix(), nonce, email))
			_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "x", "id_token": id})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"issuer": idp.URL, "authorization_endpoint": idp.URL + "/auth", "token_endpoint": idp.URL + "/token"})
	}))
	defer idp.Close()

	svc := New(app, []byte("test-secret-web-0123456789012345"), time.Minute, time.Hour)
	sso := NewSSO(SSOConfig{Issuer: idp.URL, ClientID: "hr", ClientSecret: "rahasia", RedirectURI: web + "/api/v1/auth/sso/callback"}, web)
	router := chi.NewRouter()
	NewHandler(svc, sso).Routes(router)

	call := func(method, path, body string, cookie *http.Cookie, headers ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, web+"/api/v1/auth"+path, strings.NewReader(body))
		if cookie != nil {
			r.AddCookie(cookie)
		}
		for i := 0; i < len(headers); i += 2 {
			r.Header.Set(headers[i], headers[i+1])
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w
	}
	session := func(w *httptest.ResponseRecorder) *http.Cookie {
		for _, c := range w.Result().Cookies() {
			if c.Name == "__Secure-eraya_hr_session" {
				return c
			}
		}
		return nil
	}
	tokens := func(w *httptest.ResponseRecorder) (out struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
	}) {
		t.Helper()
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	status := func(name string, w *httptest.ResponseRecorder, want int) {
		t.Helper()
		if w.Code != want {
			t.Fatalf("%s: status %d, mau %d: %s", name, w.Code, want, w.Body)
		}
	}
	// strict memeriksa semua atribut cookie dan bahwa JSON tidak memuat token itu.
	strict := func(name string, w *httptest.ResponseRecorder) *http.Cookie {
		t.Helper()
		c := session(w)
		if c == nil || c.Value == "" || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode || c.Path != "/api/v1/auth" || c.Domain != "" || c.MaxAge != 3600 {
			t.Fatalf("%s: cookie %+v", name, c)
		}
		if strings.Contains(w.Body.String(), "refresh_token") || strings.Contains(w.Body.String(), c.Value) {
			t.Fatalf("%s: refresh token bocor ke JSON", name)
		}
		return c
	}
	creds := fmt.Sprintf(`{"email":%q,"password":"Rahasia123!"}`, email)
	asWeb := []string{webSessionHeader, "1", "Sec-Fetch-Site", "same-origin", "Origin", web}
	login := func() *http.Cookie {
		t.Helper()
		w := call("POST", "/login", creds, nil, asWeb...)
		status("login web", w, 200)
		return strict("login web", w)
	}

	c1 := login()
	for _, h := range [][]string{{"Sec-Fetch-Site", "cross-site"}, {"Sec-Fetch-Site", "same-site"}, {"Origin", "https://jahat.contoh"}} {
		for _, path := range []string{"/refresh", "/logout", "/login"} {
			w := call("POST", path, `{}`, c1, h...)
			status(path+" dari situs lain", w, 403)
			if session(w) != nil {
				t.Fatalf("%s dari situs lain mengubah cookie", path)
			}
		}
	}

	w := call("POST", "/refresh", `{}`, c1, asWeb...)
	status("rotasi", w, 200)
	c2 := strict("rotasi", w)
	if c2.Value == c1.Value || tokens(w).Access == "" {
		t.Fatal("rotasi harus memberi token akses dan cookie baru")
	}
	w = call("POST", "/refresh", `{}`, c1, asWeb...)
	status("cookie lama", w, 401)
	if session(w) != nil {
		t.Fatal("tab yang kalah tidak boleh menghapus cookie milik tab yang menang")
	}
	// Tanpa header pun token dari cookie tidak pernah keluar lewat JSON.
	w = call("POST", "/refresh", `{}`, c2, "Sec-Fetch-Site", "same-origin")
	status("tanpa header", w, 200)
	c3 := strict("tanpa header", w)

	// Dua tab bersamaan: tepat satu yang berhasil, dan cookie miliknya berlaku.
	var wg sync.WaitGroup
	res := make([]*httptest.ResponseRecorder, 8)
	for i := range res {
		wg.Go(func() { res[i] = call("POST", "/refresh", `{}`, c3, asWeb...) })
	}
	wg.Wait()
	var won []*http.Cookie
	for _, r := range res {
		if r.Code == 200 {
			won = append(won, session(r))
		}
	}
	if len(won) != 1 {
		t.Fatalf("%d rotasi berhasil, mau 1", len(won))
	}

	w = call("POST", "/logout", `{"idle":false}`, won[0], asWeb...)
	status("logout", w, 200)
	if c := session(w); c == nil || c.MaxAge != -1 || c.Path != "/api/v1/auth" {
		t.Fatalf("logout harus menghapus cookie: %+v", c)
	}
	status("setelah logout", call("POST", "/refresh", `{}`, won[0], asWeb...), 401)

	// Mobile: token tetap di JSON, tanpa cookie.
	w = call("POST", "/login", creds, nil, "X-Device-ID", "hp-1")
	status("login mobile", w, 200)
	mob := tokens(w)
	if mob.Refresh == "" || session(w) != nil {
		t.Fatal("login mobile harus tetap memberi refresh token di JSON tanpa cookie")
	}
	w = call("POST", "/refresh", fmt.Sprintf(`{"refresh_token":%q}`, mob.Refresh), nil, "X-Device-ID", "hp-1")
	status("refresh mobile", w, 200)
	mob = tokens(w)
	if mob.Refresh == "" || session(w) != nil {
		t.Fatal("refresh mobile berubah")
	}
	status("logout mobile", call("POST", "/logout", fmt.Sprintf(`{"refresh_token":%q}`, mob.Refresh), nil, "X-Device-ID", "hp-1"), 200)
	status("mobile setelah logout", call("POST", "/refresh", fmt.Sprintf(`{"refresh_token":%q}`, mob.Refresh), nil), 401)

	// Sesi lama di localStorage pindah ke cookie saat dirotasi oleh web versi baru.
	old := tokens(call("POST", "/login", creds, nil)).Refresh
	w = call("POST", "/refresh", fmt.Sprintf(`{"refresh_token":%q}`, old), nil, asWeb...)
	status("pindahan", w, 200)
	strict("pindahan", w)

	// SSO: sesi langsung ke cookie, tidak ada token di alamat.
	w = call("GET", "/sso/start?redirect=/auth/callback", "", nil)
	status("sso start", w, 302)
	to, _ := url.Parse(w.Header().Get("Location"))
	nonce = to.Query().Get("nonce")
	w = call("GET", "/sso/callback?code=c&state="+to.Query().Get("state"), "", w.Result().Cookies()[0], "Sec-Fetch-Site", "cross-site")
	status("sso callback", w, 302)
	if loc := w.Header().Get("Location"); loc != web+"/auth/callback" {
		t.Fatalf("sso callback: %s", loc)
	}
	status("rotasi setelah sso", call("POST", "/refresh", `{}`, strict("sso", w), asWeb...), 200)
}

// Dev lewat http: awalan __Secure- dan Secure ditolak peramban, jadi cookie-nya tanpa keduanya.
func TestWebCookieDev(t *testing.T) {
	h := NewHandler(New(nil, nil, time.Minute, time.Hour), NewSSO(SSOConfig{}, "http://127.0.0.1:5204"))
	if c := h.webCookie("x", time.Hour); c.Name != "eraya_hr_session" || c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
		t.Fatalf("cookie dev: %+v", c)
	}
}
