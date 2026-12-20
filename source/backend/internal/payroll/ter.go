package payroll

import "strings"

// Tarif Efektif Rata-rata (TER) bulanan PPh 21 pegawai tetap — Lampiran PP 58/2023.
// UpTo = batas atas penghasilan bruto bulanan (inklusif); 0 berarti tanpa batas atas.
// RateBP = tarif dalam basis poin (25 = 0,25%).
type terBracket struct {
	UpTo   int64
	RateBP int
}

var terA = []terBracket{
	{5_400_000, 0}, {5_650_000, 25}, {5_950_000, 50}, {6_300_000, 75}, {6_750_000, 100},
	{7_500_000, 125}, {8_550_000, 150}, {9_650_000, 175}, {10_050_000, 200}, {10_350_000, 225},
	{10_700_000, 250}, {11_050_000, 300}, {11_600_000, 350}, {12_500_000, 400}, {13_750_000, 500},
	{15_100_000, 600}, {16_950_000, 700}, {19_750_000, 800}, {24_150_000, 900}, {26_450_000, 1000},
	{28_000_000, 1100}, {30_050_000, 1200}, {32_400_000, 1300}, {35_400_000, 1400}, {39_100_000, 1500},
	{43_850_000, 1600}, {47_800_000, 1700}, {51_400_000, 1800}, {56_300_000, 1900}, {62_200_000, 2000},
	{68_600_000, 2100}, {77_500_000, 2200}, {89_000_000, 2300}, {103_000_000, 2400}, {125_000_000, 2500},
	{157_000_000, 2600}, {206_000_000, 2700}, {337_000_000, 2800}, {454_000_000, 2900}, {550_000_000, 3000},
	{695_000_000, 3100}, {910_000_000, 3200}, {1_400_000_000, 3300}, {0, 3400},
}

var terB = []terBracket{
	{6_200_000, 0}, {6_500_000, 25}, {6_850_000, 50}, {7_300_000, 75}, {9_200_000, 100},
	{10_750_000, 150}, {11_250_000, 200}, {11_600_000, 250}, {12_600_000, 300}, {13_600_000, 400},
	{14_950_000, 500}, {16_400_000, 600}, {18_450_000, 700}, {21_850_000, 800}, {26_000_000, 900},
	{27_700_000, 1000}, {29_350_000, 1100}, {31_450_000, 1200}, {33_950_000, 1300}, {37_100_000, 1400},
	{41_100_000, 1500}, {45_800_000, 1600}, {49_500_000, 1700}, {53_800_000, 1800}, {58_500_000, 1900},
	{64_000_000, 2000}, {71_000_000, 2100}, {80_000_000, 2200}, {93_000_000, 2300}, {109_000_000, 2400},
	{129_000_000, 2500}, {163_000_000, 2600}, {211_000_000, 2700}, {374_000_000, 2800}, {459_000_000, 2900},
	{555_000_000, 3000}, {704_000_000, 3100}, {957_000_000, 3200}, {1_405_000_000, 3300}, {0, 3400},
}

var terC = []terBracket{
	{6_600_000, 0}, {6_950_000, 25}, {7_350_000, 50}, {7_800_000, 75}, {8_850_000, 100},
	{9_800_000, 125}, {10_950_000, 150}, {11_200_000, 175}, {12_050_000, 200}, {12_950_000, 300},
	{14_150_000, 400}, {15_550_000, 500}, {17_050_000, 600}, {19_500_000, 700}, {22_700_000, 800},
	{26_600_000, 900}, {28_100_000, 1000}, {30_100_000, 1100}, {32_600_000, 1200}, {35_400_000, 1300},
	{38_900_000, 1400}, {43_000_000, 1500}, {47_400_000, 1600}, {51_200_000, 1700}, {55_800_000, 1800},
	{60_400_000, 1900}, {66_700_000, 2000}, {74_500_000, 2100}, {83_200_000, 2200}, {95_600_000, 2300},
	{110_000_000, 2400}, {134_000_000, 2500}, {169_000_000, 2600}, {221_000_000, 2700}, {390_000_000, 2800},
	{463_000_000, 2900}, {561_000_000, 3000}, {709_000_000, 3100}, {965_000_000, 3200}, {1_419_000_000, 3300},
	{0, 3400},
}

// TotalTERRows = jumlah lapisan tabel TER (44 + 40 + 41 = 125).
const TotalTERRows = 125

// ptkpMap: status PTKP -> (PTKP tahunan, kategori TER).
var ptkpMap = map[string]struct {
	PTKP     int64
	Category string
}{
	"TK/0": {54_000_000, "A"}, "TK/1": {58_500_000, "A"}, "K/0": {58_500_000, "A"},
	"TK/2": {63_000_000, "B"}, "K/1": {63_000_000, "B"}, "TK/3": {67_500_000, "B"}, "K/2": {67_500_000, "B"},
	"K/3": {72_000_000, "C"},
}

// NormalizePTKP mengubah status kosong menjadi TK/0; nilai tak dikenal mengembalikan TK/0.
func NormalizePTKP(s string) string {
	v := strings.ToUpper(strings.TrimSpace(s))
	if _, ok := ptkpMap[v]; !ok {
		return "TK/0"
	}
	return v
}

// TERCategory mengembalikan kategori TER (A/B/C) untuk status PTKP.
func TERCategory(ptkp string) string { return ptkpMap[NormalizePTKP(ptkp)].Category }

// PTKPAnnual mengembalikan PTKP tahunan untuk status PTKP.
func PTKPAnnual(ptkp string) int64 { return ptkpMap[NormalizePTKP(ptkp)].PTKP }

// terBrackets memilih tabel sesuai kategori.
func terBrackets(category string) []terBracket {
	switch category {
	case "B":
		return terB
	case "C":
		return terC
	default:
		return terA
	}
}

// TERRateBP mengembalikan tarif efektif (basis poin) untuk penghasilan bruto bulanan.
func TERRateBP(category string, gross int64) int {
	if gross < 0 {
		gross = 0
	}
	for _, b := range terBrackets(category) {
		if b.UpTo == 0 || gross <= b.UpTo {
			return b.RateBP
		}
	}
	return 3400
}

// PPh21TER menghitung PPh 21 bulanan (masa Jan–Nov) dengan TER, dibulatkan ke bawah dalam rupiah penuh
// (PMK 168/2023: jumlah PPh 21 dibulatkan ke bawah).
func PPh21TER(category string, gross int64) (tax int64, rateBP int) {
	rateBP = TERRateBP(category, gross)
	if gross <= 0 || rateBP == 0 {
		return 0, rateBP
	}
	return gross * int64(rateBP) / 10000, rateBP
}

// Pasal17Annual menghitung PPh 21 setahun (masa Desember) dengan tarif Pasal 17 UU PPh.
// Setiap lapis dibulatkan ke bawah dalam rupiah penuh.
func Pasal17Annual(pkp int64) int64 {
	if pkp <= 0 {
		return 0
	}
	type br struct {
		limit, bp int64
	}
	brackets := []br{{60_000_000, 500}, {250_000_000, 1500}, {500_000_000, 2500}, {5_000_000_000, 3000}, {0, 3500}}
	var tax, prev int64
	for _, b := range brackets {
		if b.limit == 0 {
			tax += (pkp - prev) * b.bp / 10000
			break
		}
		if pkp <= b.limit {
			tax += (pkp - prev) * b.bp / 10000
			break
		}
		tax += (b.limit - prev) * b.bp / 10000
		prev = b.limit
	}
	return tax
}

// PPh21December menghitung PPh 21 masa Desember: PPh setahun (Pasal 17) dikurangi yang sudah dipotong YTD.
// annualGrossYTD termasuk penghasilan bruto bulan Desember (dan premi BPJS perusahaan);
// pensionYTD = iuran JHT+JP karyawan setahun; pphYTD = akumulasi PPh Jan–Nov.
func PPh21December(ptkp string, annualGrossYTD, pensionYTD, pphYTD int64) (tax int64) {
	if annualGrossYTD < 0 {
		annualGrossYTD = 0
	}
	biayaJabatan := annualGrossYTD * 5 / 100
	if biayaJabatan > 6_000_000 {
		biayaJabatan = 6_000_000
	}
	net := annualGrossYTD - biayaJabatan - pensionYTD
	pkp := net - PTKPAnnual(ptkp)
	if pkp < 0 {
		pkp = 0
	}
	pkp = (pkp / 1000) * 1000 // PKP dibulatkan ke bawah ribuan
	annual := Pasal17Annual(pkp)
	tax = annual - pphYTD
	if tax < 0 {
		tax = 0
	}
	return tax
}
