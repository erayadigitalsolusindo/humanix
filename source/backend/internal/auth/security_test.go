package auth

import (
	"testing"
	"time"
)

// Vektor uji RFC 6238 (SHA1, 6 digit terakhir dari kode 8 digit).
func TestTOTPRFC6238(t *testing.T) {
	secret := []byte("12345678901234567890")
	for _, c := range []struct {
		unix int64
		want string
	}{{59, "287082"}, {1111111109, "081804"}, {1234567890, "005924"}, {2000000000, "279037"}} {
		if got := totpCode(secret, c.unix/30); got != c.want {
			t.Fatalf("T=%d: dapat %s, mau %s", c.unix, got, c.want)
		}
	}
	now := time.Unix(1111111109, 0)
	step, ok := matchTOTP(secret, "081804", now, 0)
	if !ok {
		t.Fatal("kode berlaku harus cocok")
	}
	if _, ok := matchTOTP(secret, "081804", now, step); ok {
		t.Fatal("kode yang sudah dipakai tidak boleh dipakai ulang")
	}
	if _, ok := matchTOTP(secret, totpCode(secret, step+1), now, 0); !ok {
		t.Fatal("toleransi +1 langkah")
	}
	if _, ok := matchTOTP(secret, totpCode(secret, step+3), now, 0); ok {
		t.Fatal("kode jauh di masa depan harus ditolak")
	}
}
