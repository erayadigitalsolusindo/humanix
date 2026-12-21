package extapi

import (
	"net/url"
	"testing"
)

// Vektor uji yang sama dengan dokumentasi ARUS API: implementasi kita harus identik.
func TestSignArusVector(t *testing.T) {
	q := CanonicalQuery("to=2026-10-31&outlet_id=a%20b&from=2026-10-01")
	if q != "from=2026-10-01&outlet_id=a+b&to=2026-10-31" {
		t.Fatalf("canonical query = %q", q)
	}
	got := Sign("sk_test_0123456789abcdef", StringToSign("get", "/ext/v1/items", q, "1760000000", "nonce-0123456789abcdef", nil))
	if got != "79474419417fd5fba4e79c8dbd1a0774fadd3ff0980c72ddf159bbbfeecae56a" {
		t.Fatalf("signature = %s", got)
	}
}

func TestCanonicalQueryOrder(t *testing.T) {
	if got := CanonicalQuery("a1=x&a=z&a=y"); got != "a=y&a=z&a1=x" {
		t.Fatalf("got %q", got)
	}
	if CanonicalQuery("") != "" {
		t.Fatal("query kosong harus kosong")
	}
}

func TestIPAllowlist(t *testing.T) {
	in := ClientInput{Name: "Aplikasi Uji", Scopes: []string{"auth.login"}, AllowedIPs: []string{"10.0.0.0/24", " 192.168.1.5 ", ""}}
	if err := in.normalize(); err != nil {
		t.Fatal(err)
	}
	c := Client{AllowedIPs: in.AllowedIPs}
	for ip, want := range map[string]bool{"10.0.0.9": true, "192.168.1.5": true, "192.168.1.6": false, "::ffff:10.0.0.1": true, "x": false} {
		if c.ipAllowed(ip) != want {
			t.Errorf("ipAllowed(%s) != %v", ip, want)
		}
	}
	if !(Client{}).ipAllowed("1.2.3.4") {
		t.Error("allowlist kosong harus mengizinkan semua")
	}
	bad := ClientInput{Name: "", Scopes: []string{"payroll.write"}, AllowedIPs: []string{"300.1.1.1"}, RateLimit: -1}
	err := bad.normalize()
	ie, ok := err.(*InputError)
	if !ok || len(ie.Fields) != 4 {
		t.Fatalf("validasi = %v", err)
	}
}

func TestDateRange(t *testing.T) {
	cases := []struct {
		from, to string
		max      int
		bad      bool
	}{
		{"2026-12-01", "2026-12-31", 31, false},
		{"2026-12-01", "2027-01-01", 31, true},
		{"2026-12-02", "2026-12-01", 31, true},
		{"2026-01-01", "2026-04-02", 92, false},
		{"x", "2026-01-01", 92, true},
	}
	for _, c := range cases {
		f := map[string]string{}
		dateRange(url.Values{"from": {c.from}, "to": {c.to}}, f, c.max)
		if (len(f) > 0) != c.bad {
			t.Errorf("%s..%s max %d: fields=%v", c.from, c.to, c.max, f)
		}
	}
}
