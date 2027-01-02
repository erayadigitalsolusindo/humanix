package auth_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/directory"
	"eraya-hr/backend/internal/platform/crypto"
)

// Alur OIDC HR → IAS lewat router: authorize, token, dan semua penolakannya.
func TestOIDCFlowDB(t *testing.T) {
	appDSN, ownerDSN, redisURL := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_DATABASE_OWNER_URL"), os.Getenv("TEST_REDIS_URL")
	if appDSN == "" || ownerDSN == "" || redisURL == "" {
		t.Skip("TEST_DATABASE_URL / TEST_DATABASE_OWNER_URL / TEST_REDIS_URL not set")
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
	opt, err := redis.ParseURL(redisURL)
	if err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(opt)
	defer rdb.Close()

	const (
		pass     = "Rahasia123!"
		secret   = "0123456789abcdef0123456789abcdef"
		callback = "https://ias.test/auth/eraya/callback"
		verifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKCS8PrivateKey(key)
	cfg := auth.OIDCConfig{WebBaseURL: "https://hr.test", IASWebURL: "https://ias.test", ClientSecret: secret,
		SigningKey: base64.StdEncoding.EncodeToString(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))}
	svc := auth.New(app, []byte("0123456789abcdef0123456789abcdef"), time.Hour, 24*time.Hour)
	router := func(rdb *redis.Client) http.Handler {
		o, err := auth.NewOIDC(svc, rdb, cfg)
		if err != nil {
			t.Fatal(err)
		}
		r := chi.NewRouter()
		auth.NewHandler(svc, auth.NewSSO(auth.SSOConfig{}, "")).Routes(r)
		o.Routes(r)
		return r
	}
	h := router(rdb)

	suffix := uuid.NewString()[:8]
	email := "oidc-" + suffix + "@oidc.test"
	co, err := directory.New(app).Bootstrap(ctx, directory.BootstrapInput{Email: email, Name: "Budi OIDC", Password: pass, Company: "OIDC A"})
	if err != nil {
		t.Fatal(err)
	}
	var accID uuid.UUID
	if err := owner.QueryRow(ctx, `UPDATE accounts SET email_verified_at = now() WHERE email = $1 RETURNING id`, email).Scan(&accID); err != nil {
		t.Fatal(err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := owner.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	// Perusahaan kedua milik akun yang sama, tanpa akses ias.
	coB, err := directory.New(app).CreateCompany(ctx, accID, directory.CompanyInput{Name: "OIDC B"})
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id IN (SELECT organization_id FROM companies WHERE id = ANY($1))`, []uuid.UUID{co.ID, coB.ID}) //nolint:errcheck // bersih-bersih
	defer owner.Exec(ctx, `DELETE FROM accounts WHERE id = $1`, accID)                                                                                    //nolint:errcheck // bersih-bersih
	grant := func(company uuid.UUID, apps ...string) {
		t.Helper()
		exec(`UPDATE company_members SET apps = $3 WHERE company_id = $1 AND account_id = $2`, company, accID, apps)
	}
	grant(co.ID, "hr", "ias")

	login := func() string {
		t.Helper()
		pair, err := svc.LoginChannel(ctx, email, pass, "", auth.ChannelWeb)
		if err != nil {
			t.Fatal(err)
		}
		return pair.AccessToken
	}
	sum := sha256.Sum256([]byte(verifier))
	request := func(change map[string]string) string {
		in := map[string]string{"client_id": "ias", "redirect_uri": callback, "response_type": "code", "scope": "openid profile email",
			"state": "st&1", "nonce": "n-1", "code_challenge": base64.RawURLEncoding.EncodeToString(sum[:]), "code_challenge_method": "S256"}
		for k, v := range change {
			in[k] = v
		}
		b, _ := json.Marshal(in)
		return string(b)
	}
	authorize := func(h http.Handler, bearer, body string) (int, map[string]any) {
		r := httptest.NewRequest("POST", "/api/v1/auth/oidc/authorize", strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	getCode := func(bearer string) string {
		t.Helper()
		status, out := authorize(h, bearer, request(nil))
		to, _ := out["redirect_to"].(string)
		u, err := url.Parse(to)
		if status != 200 || err != nil || !strings.HasPrefix(to, callback+"?") || u.Query().Get("state") != "st&1" || u.Query().Get("code") == "" {
			t.Fatalf("authorize: %d %v", status, out)
		}
		return u.Query().Get("code")
	}
	exchange := func(h http.Handler, code string, change map[string]string) (int, map[string]any) {
		f := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {callback},
			"client_id": {"ias"}, "client_secret": {secret}, "code_verifier": {verifier}}
		for k, v := range change {
			f.Set(k, v)
		}
		r := httptest.NewRequest("POST", "/api/oidc/token", strings.NewReader(f.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	wantGrantErr := func(name string, status int, out map[string]any) {
		t.Helper()
		if status != 400 || out["error"] != "invalid_grant" || out["id_token"] != nil {
			t.Errorf("%s: %d %v, mau 400 invalid_grant", name, status, out)
		}
	}
	wantAuthErr := func(name, bearer string, change map[string]string, status int, code string) {
		t.Helper()
		got, out := authorize(h, bearer, request(change))
		e, _ := out["error"].(map[string]any)
		if got != status || e["code"] != code || out["redirect_to"] != nil {
			t.Errorf("%s: %d %v, mau %d %s", name, got, out, status, code)
		}
	}
	bearer := login()

	t.Run("berhasil", func(t *testing.T) {
		status, out := exchange(h, getCode(bearer), nil)
		if status != 200 {
			t.Fatalf("token: %d %v", status, out)
		}
		// Verifikasi seperti klien: kunci dari jwks menurut kid.
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/api/oidc/jwks", nil))
		var set struct{ Keys []map[string]string }
		if err := json.Unmarshal(w.Body.Bytes(), &set); err != nil || len(set.Keys) != 1 || set.Keys[0]["d"] != "" {
			t.Fatalf("jwks: %v %s", err, w.Body)
		}
		claims := jwt.MapClaims{}
		_, err := jwt.ParseWithClaims(out["id_token"].(string), claims, func(tok *jwt.Token) (any, error) {
			if tok.Header["kid"] != set.Keys[0]["kid"] {
				return nil, errors.New("kid tidak cocok")
			}
			n, _ := base64.RawURLEncoding.DecodeString(set.Keys[0]["n"])
			e, _ := base64.RawURLEncoding.DecodeString(set.Keys[0]["e"])
			return &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}, nil
		}, jwt.WithValidMethods([]string{"RS256"}), jwt.WithIssuer("https://hr.test/api/oidc"), jwt.WithAudience("ias"), jwt.WithExpirationRequired(), jwt.WithIssuedAt())
		if err != nil {
			t.Fatal(err)
		}
		if claims["sub"] != accID.String() || claims["nonce"] != "n-1" || claims["email"] != email || claims["email_verified"] != true || claims["name"] != "Budi OIDC" {
			t.Fatalf("klaim: %v", claims)
		}
		var n int
		if err := owner.QueryRow(ctx, `SELECT count(*) FROM auth_sessions WHERE id::text = $1 AND account_id = $2`, claims["sid"], accID).Scan(&n); err != nil || n != 1 {
			t.Fatalf("sid bukan sesi HR: %v %v", claims["sid"], err)
		}
		// Sesi ditandai pernah membuka IAS lewat perusahaan pemberi akses.
		if err := owner.QueryRow(ctx, `SELECT count(*) FROM auth_sessions WHERE id::text = $1 AND ias_company_id = $2`, claims["sid"], co.ID).Scan(&n); err != nil || n != 1 {
			t.Fatalf("tanda ias_company_id: %d %v", n, err)
		}
		// Kedua token dari server OIDC tidak berlaku di API HR.
		for _, k := range []string{"access_token", "id_token"} {
			r := httptest.NewRequest("GET", "/api/v1/auth/me", nil)
			r.Header.Set("Authorization", "Bearer "+out[k].(string))
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != 401 {
				t.Errorf("%s diterima API HR: %d", k, w.Code)
			}
		}
	})

	t.Run("kode sekali pakai", func(t *testing.T) {
		code := getCode(bearer)
		if status, out := exchange(h, code, nil); status != 200 {
			t.Fatalf("pertama: %d %v", status, out)
		}
		status, out := exchange(h, code, nil)
		wantGrantErr("kedua kali", status, out)

		code = getCode(bearer)
		var wg sync.WaitGroup
		res := make(chan int, 20)
		for range cap(res) {
			wg.Go(func() { s, _ := exchange(h, code, nil); res <- s })
		}
		wg.Wait()
		close(res)
		ok := 0
		for s := range res {
			if s == 200 {
				ok++
			}
		}
		if ok != 1 {
			t.Fatalf("penukaran bersamaan berhasil %d kali, mau 1", ok)
		}
	})

	t.Run("kode kedaluwarsa", func(t *testing.T) {
		code := getCode(bearer)
		k := "hr:oidc-code:" + crypto.HashToken(code)
		if ttl := rdb.TTL(ctx, k).Val(); ttl <= 0 || ttl > time.Minute {
			t.Fatalf("masa berlaku kode = %v, mau ≤ 60 detik", ttl)
		}
		rdb.PExpire(ctx, k, time.Millisecond)
		time.Sleep(20 * time.Millisecond)
		status, out := exchange(h, code, nil)
		wantGrantErr("kedaluwarsa", status, out)
	})

	t.Run("penukaran salah", func(t *testing.T) {
		for name, change := range map[string]map[string]string{
			"PKCE salah":            {"code_verifier": strings.Repeat("x", 43)},
			"tanpa PKCE":            {"code_verifier": ""},
			"redirect_uri berbeda":  {"redirect_uri": "https://evil.test/cb"},
			"kode tidak dikenal":    {"code": "abc"},
			"tanpa redirect_uri":    {"redirect_uri": ""},
			"kode kosong":           {"code": ""},
			"verifier = tantangan ": {"code_verifier": base64.RawURLEncoding.EncodeToString(sum[:])},
		} {
			status, out := exchange(h, getCode(bearer), change)
			wantGrantErr(name, status, out)
		}
		code := getCode(bearer)
		for name, change := range map[string]map[string]string{
			"secret salah": {"client_secret": strings.Repeat("x", 32)}, "tanpa secret": {"client_secret": ""}, "klien lain": {"client_id": "lain"},
		} {
			if status, out := exchange(h, code, change); status != 401 || out["error"] != "invalid_client" {
				t.Errorf("%s: %d %v", name, status, out)
			}
		}
		// Secret salah tidak menghanguskan kode.
		if status, out := exchange(h, code, nil); status != 200 {
			t.Errorf("setelah secret salah: %d %v", status, out)
		}
	})

	t.Run("authorize ditolak", func(t *testing.T) {
		wantAuthErr("redirect_uri lain", bearer, map[string]string{"redirect_uri": "https://evil.test/cb"}, 400, "HR-AUTH-024")
		wantAuthErr("redirect_uri mirip", bearer, map[string]string{"redirect_uri": callback + "/"}, 400, "HR-AUTH-024")
		wantAuthErr("klien lain", bearer, map[string]string{"client_id": "lain"}, 400, "HR-AUTH-024")
		wantAuthErr("response_type", bearer, map[string]string{"response_type": "token"}, 400, "HR-AUTH-025")
		wantAuthErr("tanpa openid", bearer, map[string]string{"scope": "profile email"}, 400, "HR-AUTH-025")
		wantAuthErr("PKCE plain", bearer, map[string]string{"code_challenge_method": "plain"}, 400, "HR-AUTH-025")
		wantAuthErr("tanpa PKCE", bearer, map[string]string{"code_challenge": "", "code_challenge_method": ""}, 400, "HR-AUTH-025")
		wantAuthErr("tanpa login", "salah", nil, 401, "HR-AUTH-001")

		exec(`UPDATE accounts SET email_verified_at = NULL WHERE id = $1`, accID)
		wantAuthErr("email belum terverifikasi", bearer, nil, 403, "HR-AUTH-028")
		exec(`UPDATE accounts SET email = $2 WHERE id = $1`, accID, "oidc-"+suffix+auth.PlaceholderDomain)
		if status, out := exchange(h, getCode(bearer), nil); status != 200 {
			t.Errorf("email semu: %d %v", status, out)
		}
		exec(`UPDATE accounts SET email = $2, email_verified_at = now() WHERE id = $1`, accID, email)
	})

	t.Run("akses dan perusahaan", func(t *testing.T) {
		defer grant(co.ID, "hr", "ias")
		code := getCode(bearer)
		grant(co.ID, "hr")
		status, out := exchange(h, code, nil)
		wantGrantErr("ias dicabut sebelum token", status, out)
		wantAuthErr("tanpa ias", bearer, nil, 403, "HR-AUTH-027")

		// Perusahaan aktif tanpa ias, perusahaan lain punya: diizinkan dan terikat ke perusahaan lain itu.
		grant(coB.ID, "hr", "ias")
		if status, out := exchange(h, getCode(bearer), nil); status != 200 {
			t.Errorf("ias di perusahaan lain: %d %v", status, out)
		}
		// Kode terikat ke perusahaan B; akses yang pindah ke A tidak menyelamatkannya.
		code = getCode(bearer)
		grant(coB.ID, "hr")
		grant(co.ID, "hr", "ias")
		status, out = exchange(h, code, nil)
		wantGrantErr("perusahaan kode kehilangan ias", status, out)
	})

	t.Run("sesi dan akun", func(t *testing.T) {
		revoked := login()
		code := getCode(revoked)
		exec(`UPDATE auth_sessions SET revoked_at = now() WHERE account_id = $1 AND created_at = (SELECT max(created_at) FROM auth_sessions WHERE account_id = $1)`, accID)
		status, out := exchange(h, code, nil)
		wantGrantErr("sesi dicabut sebelum token", status, out)
		wantAuthErr("sesi dicabut", revoked, nil, 401, "HR-AUTH-001") // sudah ditolak Authenticate

		expired := login()
		exec(`UPDATE auth_sessions SET expires_at = now() - interval '1 second' WHERE account_id = $1 AND created_at = (SELECT max(created_at) FROM auth_sessions WHERE account_id = $1)`, accID)
		wantAuthErr("sesi kedaluwarsa", expired, nil, 401, "HR-AUTH-002")

		code = getCode(bearer)
		exec(`UPDATE accounts SET status = 'disabled' WHERE id = $1`, accID)
		status, out = exchange(h, code, nil)
		wantGrantErr("akun dinonaktifkan sebelum token", status, out)
		wantAuthErr("akun nonaktif", bearer, nil, 403, "HR-AUTH-026")
		exec(`UPDATE accounts SET status = 'active' WHERE id = $1`, accID)
	})

	t.Run("kode ditukar bersamaan dengan logout", func(t *testing.T) {
		for range 15 {
			p, err := svc.LoginChannel(ctx, email, pass, "", auth.ChannelWeb)
			if err != nil {
				t.Fatal(err)
			}
			code := getCode(p.AccessToken)
			var status int
			var wg sync.WaitGroup
			wg.Go(func() { status, _ = exchange(h, code, nil) })
			wg.Go(func() { _ = svc.Logout(ctx, p.RefreshToken, false) })
			wg.Wait()
			// id_token terbit = sesi tercabut itu wajib bertanda, agar IAS diberi tahu.
			var marked bool
			if err := owner.QueryRow(ctx, `SELECT ias_company_id IS NOT NULL FROM auth_sessions WHERE account_id = $1 AND revoked_at IS NOT NULL ORDER BY revoked_at DESC LIMIT 1`, accID).Scan(&marked); err != nil {
				t.Fatal(err)
			}
			if marked != (status == 200) {
				t.Fatalf("token %d tetapi tanda %v", status, marked)
			}
		}
	})

	t.Run("redis mati", func(t *testing.T) {
		dead := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", MaxRetries: -1})
		defer dead.Close()
		down := router(dead)
		if status, out := authorize(down, bearer, request(nil)); status != 503 || out["redirect_to"] != nil {
			t.Errorf("authorize: %d %v", status, out)
		}
		if status, out := exchange(down, "abc", nil); status != 503 || out["id_token"] != nil {
			t.Errorf("token: %d %v", status, out)
		}
	})
}
