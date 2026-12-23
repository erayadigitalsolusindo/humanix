package auth

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestSanitizeRedirect(t *testing.T) {
	cases := map[string]string{
		"":                                       "/",
		"/members":                               "/members",
		"//evil.example":                         "/",
		"https://evil.com":                       "/",
		"/a\\b":                                  "/",
		"/\t/evil.example":                       "/",
		"/a\x7f":                                 "/",
		"/auth/callback?next=%2Fsso%2Fauthorize": "/auth/callback?next=%2Fsso%2Fauthorize",
		"members":                                "/",
	}
	for in, want := range cases {
		if got := sanitizeRedirect(in); got != want {
			t.Errorf("sanitizeRedirect(%q) = %q, mau %q", in, got, want)
		}
	}
}

func TestPKCEChallenge(t *testing.T) {
	// Vektor uji RFC 7636 Lampiran B.
	verifier := "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	const want = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
	if got := pkceChallenge(verifier); got != want {
		t.Fatalf("pkceChallenge = %q, mau %q", got, want)
	}
}

func TestSSOStateRoundTrip(t *testing.T) {
	svc := NewSSO(SSOConfig{Issuer: "https://sso.contoh.id", ClientID: "hr", ClientSecret: "rahasia", RedirectURI: "https://hr.contoh.id/api/v1/auth/sso/callback"}, "http://localhost:5204")
	st := ssoState{State: "s", Nonce: "n", Verifier: "v", Redirect: "/members", Exp: time.Now().Add(time.Minute).Unix()}
	val, err := svc.signState(st)
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.verifyState(val)
	if err != nil {
		t.Fatalf("verifyState: %v", err)
	}
	if got.State != "s" || got.Redirect != "/members" {
		t.Fatalf("state tidak cocok: %+v", got)
	}
	// Ubah satu karakter tanda tangan → harus ditolak.
	parts := strings.SplitN(val, ".", 2)
	if _, err := svc.verifyState(parts[0] + "." + parts[1] + "x"); err == nil {
		t.Fatal("tanda tangan palsu harus ditolak")
	}
	// Kedaluwarsa → ditolak.
	st.Exp = time.Now().Add(-time.Minute).Unix()
	old, _ := svc.signState(st)
	if _, err := svc.verifyState(old); err == nil {
		t.Fatal("state kedaluwarsa harus ditolak")
	}
}

func TestParseIDTokenRejectsWrongNonce(t *testing.T) {
	svc := NewSSO(SSOConfig{Issuer: "https://sso.contoh.id", ClientID: "hr", ClientSecret: "rahasia", RedirectURI: "https://hr.contoh.id/cb"}, "")
	payload := fmt.Sprintf(`{"iss":"https://sso.contoh.id","sub":"u1","aud":["hr"],"exp":%d,"nonce":"n","email":"a@b.id"}`, time.Now().Add(time.Minute).Unix())
	id := fakeIDToken(payload)
	if _, err := svc.parseIDToken(id, "https://sso.contoh.id", "n"); err != nil {
		t.Fatalf("token valid ditolak: %v", err)
	}
	if _, err := svc.parseIDToken(id, "https://sso.contoh.id", "salah"); err == nil {
		t.Fatal("nonce salah harus ditolak")
	}
	if _, err := svc.parseIDToken(id, "https://sso.lain.id", "n"); err == nil {
		t.Fatal("issuer salah harus ditolak")
	}
}

// fakeIDToken membuat JWT tanpa tanda tangan. Token diterima langsung dari token endpoint lewat TLS,
// jadi parseIDToken hanya memeriksa klaim (iss, aud, exp, nonce) tanpa memverifikasi signature.
func fakeIDToken(payload string) string {
	enc := base64.RawURLEncoding.EncodeToString
	return enc([]byte(`{"alg":"none"}`)) + "." + enc([]byte(payload)) + "."
}
