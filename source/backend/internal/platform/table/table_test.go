package table

import "testing"

func TestXLSXRoundTrip(t *testing.T) {
	if Value("1500000") != int64(1_500_000) || Value("2.50") != 2.5 || Value("012345") != "012345" || Value("2026-11") != "2026-11" {
		t.Fatal("konversi sel xlsx salah")
	}
	data, err := XLSX([]string{"nama", "no"}, [][]string{{"Budi", "0812"}})
	if err != nil || len(data) < 4 || string(data[:2]) != "PK" {
		t.Fatalf("xlsx tidak valid: %v", err)
	}
	rows, err := ReadXLSX(data)
	if err != nil || len(rows) != 2 || rows[1][0] != "Budi" || rows[1][1] != "0812" {
		t.Fatalf("baca ulang xlsx: %v %v", rows, err)
	}
}
