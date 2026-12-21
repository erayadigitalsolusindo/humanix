package org

import "testing"

func TestNormalizeIPsAndAllowed(t *testing.T) {
	got, err := NormalizeIPs([]string{" 192.168.1.10 ", "10.0.0.5/8", "", "192.168.1.10", "2001:db8::1"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"192.168.1.10/32", "10.0.0.0/8", "2001:db8::1/128"}
	if len(got) != len(want) {
		t.Fatalf("dapat %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("dapat %v, mau %v", got, want)
		}
	}
	if _, err := NormalizeIPs([]string{"bukan-ip"}); err == nil {
		t.Fatal("IP salah harus ditolak")
	}
	cases := []struct {
		ip   string
		want bool
	}{{"192.168.1.10", true}, {"192.168.1.11", false}, {"10.20.30.40", true}, {"::ffff:10.1.1.1", true}, {"", false}}
	for _, c := range cases {
		if IPAllowed(c.ip, got) != c.want {
			t.Errorf("IPAllowed(%q) != %v", c.ip, c.want)
		}
	}
	if !IPAllowed("1.2.3.4", nil) {
		t.Error("daftar kosong harus mengizinkan semua")
	}
}
