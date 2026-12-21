package payroll

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/employee"
)

// BPJSSettings adalah parameter iuran BPJS per perusahaan (tarif tetap diatur di kode).
type BPJSSettings struct {
	JKKRate    float64 `json:"jkk_rate"`     // persen, sesuai kelompok risiko: 0,24 | 0,54 | 0,89 | 1,27 | 1,74
	KesWageCap int64   `json:"kes_wage_cap"` // batas atas upah BPJS Kesehatan
	JPWageCap  int64   `json:"jp_wage_cap"`  // batas atas upah JP; disesuaikan BPJS tiap Maret
	MinWage    int64   `json:"min_wage"`     // UMK/UMP; dasar upah di bawahnya dinaikkan ke nilai ini (0 = tidak diatur)
	JPMaxAge   int     `json:"jp_max_age"`   // usia pensiun JP; sejak usia ini JP tidak lagi diiur
}

var DefaultBPJSSettings = BPJSSettings{JKKRate: 0.24, KesWageCap: 12_000_000, JPWageCap: 10_547_400, JPMaxAge: 59} // usia pensiun PP 45/2015: 59 untuk 2025–2027

var validJKK = map[float64]bool{0.24: true, 0.54: true, 0.89: true, 1.27: true, 1.74: true}

// Kode komponen BPJS di breakdown slip.
const (
	BPJSKes = "BPJS_KES"
	BPJSJHT = "JHT"
	BPJSJKK = "JKK"
	BPJSJKM = "JKM"
	BPJSJP  = "JP"
	// Iuran anggota keluarga tambahan BPJS Kesehatan (Perpres 82/2018 Pasal 30 jo. Perpres 64/2020: 1% per orang).
	BPJSKesFamily = "BPJS_KES_KEL"
)

func pct(base int64, percent float64) int64 {
	return int64(math.Round(float64(base) * percent / 100))
}

// CalcBPJS menghitung iuran BPJS bulanan dari upah (gaji pokok + tunjangan tetap).
// Porsi karyawan ber-kind "bpjs" (memotong gaji); porsi perusahaan ber-kind "bpjs_company" (beban perusahaan).
// Upah di bawah UMK (s.MinWage) dihitung sebesar UMK. family = jumlah anggota keluarga tambahan BPJS Kesehatan
// (1% per orang, porsi karyawan). jpOff = karyawan sudah mencapai usia pensiun, JP tidak diiur.
// JKP (PP 37/2021 jo. PP 6/2025) dibiayai pemerintah + rekomposisi iuran JKK/JKM, jadi tidak menambah baris di sini.
func CalcBPJS(wage int64, kes, tk bool, s BPJSSettings, family int, jpOff bool) []BreakdownItem {
	out := []BreakdownItem{}
	if wage <= 0 {
		return out
	}
	if wage < s.MinWage {
		wage = s.MinWage
	}
	capped := func(limit int64) int64 {
		if limit > 0 && wage > limit {
			return limit
		}
		return wage
	}
	add := func(code, name, kind string, amount int64) {
		if amount > 0 {
			out = append(out, BreakdownItem{Code: code, Name: name, Kind: kind, Amount: amount})
		}
	}
	if kes {
		base := capped(s.KesWageCap)
		add(BPJSKes, "BPJS Kesehatan (1%)", "bpjs", pct(base, 1))
		add(BPJSKes, "BPJS Kesehatan (4%) perusahaan", "bpjs_company", pct(base, 4))
		if family > 0 {
			add(BPJSKesFamily, "BPJS Kesehatan keluarga tambahan (1% x "+itoa(family)+")", "bpjs", pct(base, float64(family)))
		}
	}
	if tk {
		jp := capped(s.JPWageCap)
		add(BPJSJHT, "BPJS TK JHT (2%)", "bpjs", pct(wage, 2))
		if !jpOff {
			add(BPJSJP, "BPJS TK JP (1%)", "bpjs", pct(jp, 1))
		}
		add(BPJSJHT, "BPJS TK JHT (3,7%) perusahaan", "bpjs_company", pct(wage, 3.7))
		add(BPJSJKK, "BPJS TK JKK perusahaan", "bpjs_company", pct(wage, s.JKKRate))
		add(BPJSJKM, "BPJS TK JKM (0,3%) perusahaan", "bpjs_company", pct(wage, 0.3))
		if !jpOff {
			add(BPJSJP, "BPJS TK JP (2%) perusahaan", "bpjs_company", pct(jp, 2))
		}
	}
	return out
}

// ageAt: usia penuh (tahun) pada tanggal at.
func ageAt(birth, at time.Time) int {
	age := at.Year() - birth.Year()
	if at.Month() < birth.Month() || (at.Month() == birth.Month() && at.Day() < birth.Day()) {
		age--
	}
	return age
}

// isDeductionKind: kind breakdown yang memotong take home pay.
func isDeductionKind(kind string) bool {
	switch kind {
	case "earning", "overtime", "reimbursement", "bpjs_company", "tax_dtp":
		return false
	}
	return true
}

func (s *Service) GetBPJSSettings(ctx context.Context, companyID uuid.UUID) (BPJSSettings, error) {
	out := DefaultBPJSSettings
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		return loadBPJSSettings(ctx, tx, companyID, &out)
	})
	return out, err
}

func loadBPJSSettings(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, out *BPJSSettings) error {
	err := tx.QueryRow(ctx, `SELECT jkk_rate::float8, kes_wage_cap, jp_wage_cap, min_wage, jp_max_age FROM bpjs_settings WHERE company_id=$1`, companyID).
		Scan(&out.JKKRate, &out.KesWageCap, &out.JPWageCap, &out.MinWage, &out.JPMaxAge)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	return err
}

func (s *Service) SetBPJSSettings(ctx context.Context, companyID, accountID uuid.UUID, in BPJSSettings) (BPJSSettings, error) {
	fields := map[string]string{}
	if !validJKK[in.JKKRate] {
		fields["jkk_rate"] = "pilih 0.24, 0.54, 0.89, 1.27, atau 1.74"
	}
	if in.KesWageCap <= 0 {
		fields["kes_wage_cap"] = "wajib lebih dari 0"
	}
	if in.JPWageCap <= 0 {
		fields["jp_wage_cap"] = "wajib lebih dari 0"
	}
	if in.MinWage < 0 {
		fields["min_wage"] = "tidak boleh negatif"
	}
	if in.JPMaxAge < 56 || in.JPMaxAge > 65 {
		fields["jp_max_age"] = "antara 56 dan 65"
	}
	if len(fields) > 0 {
		return BPJSSettings{}, inputErr(fields)
	}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO bpjs_settings (company_id, jkk_rate, kes_wage_cap, jp_wage_cap, min_wage, jp_max_age) VALUES ($1,$2,$3,$4,$5,$6)
			ON CONFLICT (company_id) DO UPDATE SET jkk_rate=EXCLUDED.jkk_rate, kes_wage_cap=EXCLUDED.kes_wage_cap, jp_wage_cap=EXCLUDED.jp_wage_cap,
				min_wage=EXCLUDED.min_wage, jp_max_age=EXCLUDED.jp_max_age, updated_at=now()`,
			companyID, in.JKKRate, in.KesWageCap, in.JPWageCap, in.MinWage, in.JPMaxAge); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "payroll.bpjs_settings.set", "bpjs_settings", companyID.String(),
			map[string]any{"jkk_rate": in.JKKRate, "kes_wage_cap": in.KesWageCap, "jp_wage_cap": in.JPWageCap, "min_wage": in.MinWage, "jp_max_age": in.JPMaxAge})
	})
	if err != nil {
		return BPJSSettings{}, err
	}
	return in, nil
}

// GetBPJSFamily: jumlah anggota keluarga tambahan BPJS Kesehatan seorang karyawan.
func (s *Service) GetBPJSFamily(ctx context.Context, companyID, employeeID uuid.UUID) (int, error) {
	var n int
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT bpjs_family_extra FROM employees WHERE company_id=$1 AND id=$2`, companyID, employeeID).Scan(&n)
		if errors.Is(err, pgx.ErrNoRows) {
			return employee.ErrNotFound
		}
		return err
	})
	return n, err
}

func (s *Service) SetBPJSFamily(ctx context.Context, companyID, accountID, employeeID uuid.UUID, n int) error {
	if n < 0 || n > 10 {
		return inputErr(map[string]string{"bpjs_family_extra": "antara 0 dan 10"})
	}
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE employees SET bpjs_family_extra=$3 WHERE company_id=$1 AND id=$2`, companyID, employeeID, n)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return employee.ErrNotFound
		}
		return activity.Log(ctx, tx, companyID, &accountID, "payroll.bpjs_family.set", "employee", employeeID.String(), map[string]any{"bpjs_family_extra": n})
	})
}
