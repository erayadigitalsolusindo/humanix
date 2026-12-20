package payroll

import "testing"

func TestTERTableComplete(t *testing.T) {
	if len(terA) != 44 || len(terB) != 40 || len(terC) != 41 {
		t.Fatalf("jumlah lapis TER salah: A=%d B=%d C=%d", len(terA), len(terB), len(terC))
	}
	if len(terA)+len(terB)+len(terC) != TotalTERRows {
		t.Fatalf("total harus %d", TotalTERRows)
	}
	for name, tbl := range map[string][]terBracket{"A": terA, "B": terB, "C": terC} {
		for i := 1; i < len(tbl); i++ {
			if tbl[i].UpTo != 0 && tbl[i].UpTo <= tbl[i-1].UpTo {
				t.Errorf("kategori %s: batas atas tidak naik di baris %d", name, i+1)
			}
			if tbl[i].RateBP < tbl[i-1].RateBP {
				t.Errorf("kategori %s: tarif turun di baris %d", name, i+1)
			}
		}
		if tbl[len(tbl)-1].UpTo != 0 || tbl[len(tbl)-1].RateBP != 3400 {
			t.Errorf("kategori %s: baris terakhir harus tanpa batas 34%%", name)
		}
	}
}

// Verifikasi terhadap contoh resmi PMK 168/2023 (Tuan A, K/0 => kategori A) dan PP 58/2023.
func TestTEROfficialSamples(t *testing.T) {
	cases := []struct {
		ptkp  string
		gross int64
		want  int // basis poin
	}{
		{"K/0", 30_080_000, 1300},
		{"K/0", 35_080_000, 1400},
		{"K/0", 50_080_000, 1800},
		{"TK/0", 10_000_000, 200},
		{"TK/0", 5_400_000, 0},
		{"TK/0", 5_400_001, 25},
		{"TK/2", 8_850_000, 100}, // kategori B tidak punya lapis 1,25%
		{"K/3", 8_850_001, 125},  // kategori C punya lapis 1,25%
		{"K/1", 8_850_001, 100},
		{"K/3", 2_000_000_000, 3400},
	}
	for _, c := range cases {
		if got := TERRateBP(TERCategory(c.ptkp), c.gross); got != c.want {
			t.Errorf("TER %s bruto %d: dapat %d bp, ingin %d bp", c.ptkp, c.gross, got, c.want)
		}
	}
	if got, _ := PPh21TER("A", 10_000_000); got != 200_000 {
		t.Errorf("PPh TER 10jt kategori A = %d, ingin 200000", got)
	}
	if got, _ := PPh21TER("A", 5_400_000); got != 0 {
		t.Errorf("PPh TER 5,4jt harus 0, dapat %d", got)
	}
}

// PPh 21 dibulatkan ke bawah dalam rupiah penuh (bukan ke rupiah terdekat).
func TestTaxRoundingDown(t *testing.T) {
	// 6.299.999 x 0,75% = 47.249,9925 => 47.249 (pembulatan terdekat akan memberi 47.250).
	if got, bp := PPh21TER("A", 6_299_999); bp != 75 || got != 47_249 {
		t.Fatalf("PPh21TER = %d (bp %d), ingin 47249", got, bp)
	}
	// PKP 250.000.002: 60jt x 5% + 190jt x 15% + 2 x 25% = 31.500.000,5 => 31.500.000.
	if got := Pasal17Annual(250_000_002); got != 31_500_000 {
		t.Fatalf("Pasal17Annual = %d, ingin 31500000", got)
	}
}

func TestPPh21December(t *testing.T) {
	// Bruto 10jt/bln, TK/0: setahun 120jt; biaya jabatan 6jt; net 114jt; PKP 60jt; PPh 5% = 3jt.
	if got := PPh21December("TK/0", 120_000_000, 0, 2_200_000); got != 800_000 {
		t.Errorf("Desember TK/0 = %d, ingin 800000", got)
	}
	if got := PPh21December("TK/0", 54_000_000, 0, 0); got != 0 {
		t.Errorf("bruto 54jt setahun harus 0, dapat %d", got)
	}
	// 60jt: biaya jabatan 3jt, net 57jt, PKP 3jt, PPh 5% = 150rb.
	if got := PPh21December("TK/0", 60_000_000, 0, 0); got != 150_000 {
		t.Errorf("bruto 60jt setahun = %d, ingin 150000", got)
	}
}
