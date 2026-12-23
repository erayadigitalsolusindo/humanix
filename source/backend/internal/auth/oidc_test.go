package auth

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func testSigningKey(t *testing.T, bits int) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
}

func TestOIDCConfig(t *testing.T) {
	good, secret := testSigningKey(t, 2048), strings.Repeat("s", 32)
	for _, c := range []struct {
		name             string
		ias, secret, key string
		enabled, fails   bool
	}{
		{"lengkap", "https://ias.test", secret, good, true, false},
		{"semua kosong", "", "", "", false, false},
		{"tanpa alamat IAS", "", secret, good, false, false},
		{"tanpa secret", "https://ias.test", "", good, false, false},
		{"tanpa kunci", "https://ias.test", secret, "", false, false},
		{"secret pendek", "https://ias.test", "pendek", good, false, true},
		{"kunci bukan base64", "https://ias.test", secret, "!!!", false, true},
		{"kunci bukan PEM", "https://ias.test", secret, base64.StdEncoding.EncodeToString([]byte("x")), false, true},
		{"kunci 1024 bit", "https://ias.test", secret, testSigningKey(t, 1024), false, true},
		{"kunci rusak walau fitur mati", "", "", "!!!", false, true},
	} {
		o, err := NewOIDC(&Service{}, nil, OIDCConfig{WebBaseURL: "https://hr.test", IASWebURL: c.ias, ClientSecret: c.secret, SigningKey: c.key})
		if (err != nil) != c.fails {
			t.Errorf("%s: err = %v, mau galat = %v", c.name, err, c.fails)
			continue
		}
		if err != nil {
			continue
		}
		if o.Enabled() != c.enabled {
			t.Errorf("%s: Enabled = %v, mau %v", c.name, o.Enabled(), c.enabled)
		}
		if !c.enabled {
			r := chi.NewRouter()
			o.Routes(r)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest("GET", "/api/oidc/.well-known/openid-configuration", nil))
			if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "HR-AUTH-023") {
				t.Errorf("%s: fitur mati → %d %s", c.name, w.Code, w.Body)
			}
		}
	}
}

func TestOIDCLogoutRedirect(t *testing.T) {
	o, err := NewOIDC(&Service{}, nil, OIDCConfig{WebBaseURL: "https://hr.test/", IASWebURL: "https://ias.test/", ClientSecret: strings.Repeat("s", 32), SigningKey: testSigningKey(t, 2048)})
	if err != nil {
		t.Fatal(err)
	}
	r := chi.NewRouter()
	o.Routes(r)
	const good = "post_logout_redirect_uri=https%3A%2F%2Fias.test%2Flogin"
	for query, want := range map[string]string{
		"?" + good:             "https://hr.test/sso/logout?" + good,
		"?" + good + "&done=1": "https://ias.test/login",
		"":                     "https://hr.test/sso/logout",
		"?done=1":              "https://hr.test/login",
		"?post_logout_redirect_uri=https%3A%2F%2Fevil.test%2Flogin":               "https://hr.test/sso/logout",
		"?post_logout_redirect_uri=https%3A%2F%2Fevil.test%2Flogin&done=1":        "https://hr.test/login",
		"?post_logout_redirect_uri=https%3A%2F%2Fias.test%2Flogin.evil.id&done=1": "https://hr.test/login",
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", "/api/oidc/oauth/logout"+query, nil))
		if got := w.Header().Get("Location"); w.Code != http.StatusFound || got != want {
			t.Errorf("logout%s → %d %q, mau %q", query, w.Code, got, want)
		}
	}
}
