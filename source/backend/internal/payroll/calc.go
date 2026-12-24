package payroll

import (
	"math"
	"time"
)

type CalcEarning struct {
	Code   string
	Name   string
	Amount int64
	Note   string
	// NonTaxable: dibayar penuh, tetapi tidak masuk bruto PPh 21/26.
	NonTaxable bool
}

type CalcDeduction struct {
	Code      string
	Name      string
	Kind      string // deduction | kasbon | alpa | reimbursement
	Amount    int64
	Note      string
	AdvanceID string
	ReimbID   string
}

type MonthlyInput struct {
	Period         string // YYYY-MM
	BaseSalary     int64
	Earnings       []CalcEarning // pendapatan tetap (termasuk gaji pokok)
	Overtime       int64         // total upah lembur disetujui di periode
	Deductions     []CalcDeduction
	Kasbon         []CalcDeduction
	Reimbursements []CalcDeduction // reimbursement approved yang belum dibayar di run lain
	AlpaDays       int
	Workdays       int
	PTKP           string
	YTDGross       int64 // bruto payroll final Jan–Nov (tahun yang sama, sebelum bulan ini)
	YTDPPh         int64
	YTDPension     int64 // iuran JHT+JP karyawan final Jan–Nov (pengurang neto Desember)
	BPJSKes        bool  // karyawan terdaftar BPJS Kesehatan
	BPJSTK         bool  // karyawan terdaftar BPJS Ketenagakerjaan
	BPJS           BPJSSettings
	BPJSFamily     int        // anggota keluarga tambahan BPJS Kesehatan
	BirthDate      *time.Time // untuk batas usia JP; nil = JP tetap diiur
	// NonResident: WNA bukan subjek pajak dalam negeri → PPh 26 = PPh26Rate% × bruto (tanpa PTKP/TER/rekonsiliasi Desember).
	NonResident bool
	PPh26Rate   float64 // persen; 20 tanpa P3B, lebih rendah sesuai P3B
	// DTP: PPh 21 ditanggung pemerintah — tetap dihitung & dilaporkan, tetapi tidak memotong gaji.
	DTP bool
}

type MonthlyResult struct {
	EarningsTotal    int64
	NonTaxable       int64 // bagian EarningsTotal yang tidak masuk bruto PPh
	DeductionsTotal  int64
	PPh21            int64
	NetPay           int64
	BaseSalary       int64
	TERCategory      string
	TERRate          float64 // persen
	BPJSCompany      int64   // seluruh iuran BPJS porsi perusahaan
	BPJSPremium      int64   // JKK + JKM + BPJS Kesehatan perusahaan (penambah bruto PPh 21)
	PensionDeduction int64   // JHT + JP karyawan (pengurang neto PPh 21 tahunan)
	TaxType          string  // pph21 | pph26
	PPhDTP           int64   // bagian PPh 21 yang ditanggung pemerintah (tidak memotong take home pay)
	Breakdown        []BreakdownItem
}

// CalcMonthly menghitung gaji satu karyawan untuk satu periode.
// Alpa dipotong proporsional hari kerja; PPh 21 memakai TER (Jan–Nov) atau Pasal 17 (Desember).
func CalcMonthly(in MonthlyInput) MonthlyResult {
	res := MonthlyResult{Breakdown: []BreakdownItem{}}
	ptkp := NormalizePTKP(in.PTKP)
	res.TERCategory = TERCategory(ptkp)

	base := in.BaseSalary
	if base == 0 {
		for _, e := range in.Earnings {
			if e.Code == "GP" {
				base = e.Amount
			}
		}
	}
	res.BaseSalary = base

	var fixedEarnings int64
	for _, e := range in.Earnings {
		if e.Amount <= 0 {
			continue
		}
		fixedEarnings += e.Amount
		if e.NonTaxable {
			res.NonTaxable += e.Amount
			e.Note = "tidak kena pajak"
		}
		res.Breakdown = append(res.Breakdown, BreakdownItem{Code: e.Code, Name: e.Name, Kind: "earning", Amount: e.Amount, Note: e.Note})
	}
	var reimbTotal int64
	for _, r := range in.Reimbursements {
		if r.Amount <= 0 {
			continue
		}
		reimbTotal += r.Amount
		res.Breakdown = append(res.Breakdown, BreakdownItem{Code: "RMB", Name: r.Name, Kind: "reimbursement", Amount: r.Amount, Note: r.Note, ReimbID: parseUUIDPtr(r.ReimbID)})
	}
	res.EarningsTotal = fixedEarnings + in.Overtime + reimbTotal
	if in.Overtime > 0 {
		res.Breakdown = append(res.Breakdown, BreakdownItem{Code: "LM", Name: "Uang Lembur", Kind: "overtime", Amount: in.Overtime})
	}

	var deductions int64
	if in.AlpaDays > 0 && in.Workdays > 0 && base > 0 {
		alpa := int64(math.Round(float64(base) * float64(in.AlpaDays) / float64(in.Workdays)))
		if alpa > 0 {
			deductions += alpa
			res.Breakdown = append(res.Breakdown, BreakdownItem{
				Code: "ALPA", Name: "Potongan tidak masuk kerja", Kind: "alpa", Amount: alpa,
				Note: itoa(in.AlpaDays) + " hari",
			})
		}
	}
	// Batas usia JP dihitung per tanggal 1 periode, jadi bulan saat mencapai usia pensiun umumnya masih diiur.
	jpOff := false
	if in.BirthDate != nil && in.BPJS.JPMaxAge > 0 {
		if start, err := time.Parse("2006-01", in.Period); err == nil {
			jpOff = ageAt(*in.BirthDate, start) >= in.BPJS.JPMaxAge
		}
	}
	for _, b := range CalcBPJS(base, in.BPJSKes, in.BPJSTK, in.BPJS, in.BPJSFamily, jpOff) {
		res.Breakdown = append(res.Breakdown, b)
		if b.Kind == "bpjs" {
			deductions += b.Amount
			if b.Code == BPJSJHT || b.Code == BPJSJP {
				res.PensionDeduction += b.Amount
			}
			continue
		}
		res.BPJSCompany += b.Amount
		if b.Code == BPJSKes || b.Code == BPJSJKK || b.Code == BPJSJKM {
			res.BPJSPremium += b.Amount
		}
	}
	for _, d := range in.Deductions {
		if d.Amount <= 0 {
			continue
		}
		deductions += d.Amount
		kind := d.Kind
		if kind == "" {
			kind = "deduction"
		}
		res.Breakdown = append(res.Breakdown, BreakdownItem{Code: d.Code, Name: d.Name, Kind: kind, Amount: d.Amount, Note: d.Note})
	}
	for _, k := range in.Kasbon {
		if k.Amount <= 0 {
			continue
		}
		deductions += k.Amount
		var adv = k.AdvanceID
		res.Breakdown = append(res.Breakdown, BreakdownItem{Code: "KSB", Name: "Cicilan kasbon", Kind: "kasbon", Amount: k.Amount, Note: k.Note, AdvanceID: parseUUIDPtr(adv)})
	}
	res.DeductionsTotal = deductions

	taxable := res.EarningsTotal - res.NonTaxable + res.BPJSPremium
	month := 0
	if len(in.Period) >= 7 {
		month = int(in.Period[5]-'0')*10 + int(in.Period[6]-'0')
	}
	res.TaxType = "pph21"
	switch {
	case in.NonResident:
		res.TaxType, res.TERCategory, res.TERRate = "pph26", "", in.PPh26Rate
		res.PPh21 = int64(math.Round(float64(taxable) * in.PPh26Rate / 100))
	case month == 12:
		res.PPh21 = PPh21December(ptkp, in.YTDGross+taxable, in.YTDPension+res.PensionDeduction, in.YTDPPh)
		res.TERRate = 0
	default:
		tax, rateBP := PPh21TER(res.TERCategory, taxable)
		res.PPh21 = tax
		res.TERRate = float64(rateBP) / 100
	}
	if in.DTP && !in.NonResident && res.PPh21 > 0 {
		res.PPhDTP = res.PPh21
		res.Breakdown = append(res.Breakdown, BreakdownItem{Code: "PPH21DTP", Name: "PPh 21 ditanggung pemerintah (DTP)", Kind: "tax_dtp", Amount: res.PPhDTP})
	}
	withheld := res.PPh21 - res.PPhDTP
	// Potongan (di luar PPh) tidak boleh melebihi pendapatan setelah PPh; sisanya dipotong berurutan.
	if res.EarningsTotal-withheld < res.DeductionsTotal {
		available := res.EarningsTotal - withheld
		if available < 0 {
			available = 0
		}
		kept := make([]BreakdownItem, 0, len(res.Breakdown))
		var total int64
		for _, b := range res.Breakdown {
			if !isDeductionKind(b.Kind) {
				kept = append(kept, b)
				continue
			}
			if available <= 0 {
				continue
			}
			amt := b.Amount
			if amt > available {
				amt = available
			}
			if amt <= 0 {
				continue
			}
			b.Amount = amt
			kept = append(kept, b)
			total += amt
			available -= amt
		}
		res.Breakdown = kept
		res.DeductionsTotal = total
	}
	res.NetPay = res.EarningsTotal - res.DeductionsTotal - withheld
	if res.NetPay < 0 {
		res.NetPay = 0
	}
	return res
}

// ThrAmount menghitung THR berdasarkan masa kerja (bulan penuh) sampai akhir periode.
// Masa kerja >= 12 bulan: 1x upah bulanan; < 12 bulan: proporsional; < 1 bulan: 0.
func ThrAmount(monthlyWage int64, joinDate, periodLastDay time.Time) int64 {
	if monthlyWage <= 0 {
		return 0
	}
	months := (periodLastDay.Year()-joinDate.Year())*12 + int(periodLastDay.Month()-joinDate.Month())
	if periodLastDay.Day() < joinDate.Day() {
		months--
	}
	if months < 1 {
		return 0
	}
	if months >= 12 {
		return monthlyWage
	}
	return int64(math.Round(float64(monthlyWage) * float64(months) / 12))
}

// CalcTHR menghitung THR + PPh 21 (TER) satu karyawan.
func CalcTHR(period string, monthlyWage int64, joinDate, periodLastDay time.Time, ptkp string) MonthlyResult {
	return calcTHR(monthlyWage, joinDate, periodLastDay, ptkp, false, 0, false)
}

func calcTHR(monthlyWage int64, joinDate, periodLastDay time.Time, ptkp string, nonResident bool, pph26Rate float64, dtp bool) MonthlyResult {
	res := MonthlyResult{Breakdown: []BreakdownItem{}, BaseSalary: monthlyWage, TaxType: "pph21"}
	ptkp = NormalizePTKP(ptkp)
	res.TERCategory = TERCategory(ptkp)
	amount := ThrAmount(monthlyWage, joinDate, periodLastDay)
	if amount <= 0 {
		return res
	}
	res.EarningsTotal = amount
	res.Breakdown = append(res.Breakdown, BreakdownItem{Code: "THR", Name: "Tunjangan Hari Raya", Kind: "earning", Amount: amount})
	// THR dipotong PPh 21 dengan TER pada bulan dibayarkan (bukan perhitungan tahunan Desember).
	if nonResident {
		res.TaxType, res.TERCategory, res.TERRate = "pph26", "", pph26Rate
		res.PPh21 = int64(math.Round(float64(amount) * pph26Rate / 100))
	} else {
		tax, rateBP := PPh21TER(res.TERCategory, amount)
		res.PPh21 = tax
		res.TERRate = float64(rateBP) / 100
		if dtp && tax > 0 {
			res.PPhDTP = tax
			res.Breakdown = append(res.Breakdown, BreakdownItem{Code: "PPH21DTP", Name: "PPh 21 ditanggung pemerintah (DTP)", Kind: "tax_dtp", Amount: tax})
		}
	}
	res.NetPay = amount - (res.PPh21 - res.PPhDTP)
	if res.NetPay < 0 {
		res.NetPay = 0
	}
	return res
}

// OvertimePay menghitung upah lembur UU: jam pertama 1,5x, jam berikutnya 2x; upah sejam = gaji pokok/173.
func OvertimePay(monthlyWage int64, hours float64) int64 {
	if monthlyWage <= 0 || hours <= 0 {
		return 0
	}
	h1 := math.Min(hours, 1)
	h2 := math.Max(0, hours-1)
	hourly := float64(monthlyWage) / 173.0
	return int64(math.Round(hourly * (1.5*h1 + 2.0*h2)))
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}
