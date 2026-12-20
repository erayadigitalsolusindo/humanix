package crypto

import (
	"bytes"
	"testing"
)

func TestSealOpen(t *testing.T) {
	key := bytes.Repeat([]byte{7}, 32)
	ct, err := Seal(key, []byte("rahasia"))
	if err != nil {
		t.Fatal(err)
	}
	pt, err := Open(key, ct)
	if err != nil || string(pt) != "rahasia" {
		t.Fatalf("Open = %q, %v", pt, err)
	}
	other := bytes.Repeat([]byte{8}, 32)
	if _, err := Open(other, ct); err == nil {
		t.Fatal("kunci salah harus gagal")
	}
	if _, err := Seal([]byte("pendek"), []byte("x")); err == nil {
		t.Fatal("kunci bukan 32 byte harus gagal")
	}
}

func TestPassword(t *testing.T) {
	h, err := HashPassword("Rahasia123!")
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyPassword(h, "Rahasia123!") {
		t.Fatal("kata sandi benar harus lolos")
	}
	if VerifyPassword(h, "salah") {
		t.Fatal("kata sandi salah harus ditolak")
	}
	if _, err := HashPassword("pendek"); err == nil {
		t.Fatal("kata sandi < 8 karakter harus ditolak")
	}
}

func TestTokens(t *testing.T) {
	a, err := RandomToken(32)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := RandomToken(32)
	if a == b || len(a) < 40 {
		t.Fatalf("token acak tidak memadai: %q %q", a, b)
	}
	if HashToken(a) == HashToken(b) || len(HashToken(a)) != 64 {
		t.Fatal("hash token salah")
	}
}
