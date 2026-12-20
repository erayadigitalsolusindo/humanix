package payroll

import (
	"context"
	"errors"
	"math"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/db"
)

// BPJSSettings adalah parameter iuran BPJS per perusahaan (tarif tetap diatur di kode).
type BPJSSettings struct {
	JKKRate    float64 `json:"jkk_rate"`     // persen, sesuai kelompok risiko: 0,24 | 0,54 | 0,89 | 1,27 | 1,74
	KesWageCap int64   `json:"kes_wage_cap"` // batas atas upah BPJS Kesehatan
	JPWageCap  int64   `json:"jp_wage_cap"`  // batas atas upah JP; disesuaikan BPJS tiap Maret
}

var DefaultBPJSSettings = BPJSSettings{JKKRate: 0.24, KesWageCap: 12_000_000, JPWageCap: 10_547_400}

var validJKK = map[float64]bool{0.24: true, 0.54: true, 0.89: true, 1.27: true, 1.74: true}

// Kode komponen BPJS di breakdown slip.
const (
	BPJSKes = "BPJS_KES"
	BPJSJHT = "JHT"
	BPJSJKK = "JKK"
	BPJSJKM = "JKM"
	BPJSJP  = "JP"
)

func pct(base int64, percent float64) int64 {
	return int64(math.Round(float64(base) * percent / 100))
}

// CalcBPJS menghitung iuran BPJS bulanan dari upah (gaji pokok + tunjangan tetap).
// Porsi karyawan ber-kind "bpjs" (memotong gaji); porsi perusahaan ber-kind "bpjs_company" (beban perusahaan).
// shortcut: upah di bawah UMK tidak dinaikkan ke UMK, iuran keluarga tambahan BPJS Kesehatan dan
// pengecualian JP untuk karyawan di atas usia pensiun belum ditangani; tambahkan bila pilot memerlukannya.
func CalcBPJS(wage int64, kes, tk bool, s BPJSSettings) []BreakdownItem {
	out := []BreakdownItem{}
	if wage <= 0 {
		return out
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
	}
	if tk {
		jp := capped(s.JPWageCap)
		add(BPJSJHT, "BPJS TK JHT (2%)", "bpjs", pct(wage, 2))
		add(BPJSJP, "BPJS TK JP (1%)", "bpjs", pct(jp, 1))
		add(BPJSJHT, "BPJS TK JHT (3,7%) perusahaan", "bpjs_company", pct(wage, 3.7))
		add(BPJSJKK, "BPJS TK JKK perusahaan", "bpjs_company", pct(wage, s.JKKRate))
		add(BPJSJKM, "BPJS TK JKM (0,3%) perusahaan", "bpjs_company", pct(wage, 0.3))
		add(BPJSJP, "BPJS TK JP (2%) perusahaan", "bpjs_company", pct(jp, 2))
	}
	return out
}

// isDeductionKind: kind breakdown yang memotong take home pay.
func isDeductionKind(kind string) bool {
	switch kind {
	case "earning", "overtime", "reimbursement", "bpjs_company":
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
	err := tx.QueryRow(ctx, `SELECT jkk_rate::float8, kes_wage_cap, jp_wage_cap FROM bpjs_settings WHERE company_id=$1`, companyID).
		Scan(&out.JKKRate, &out.KesWageCap, &out.JPWageCap)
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
	if len(fields) > 0 {
		return BPJSSettings{}, inputErr(fields)
	}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO bpjs_settings (company_id, jkk_rate, kes_wage_cap, jp_wage_cap) VALUES ($1,$2,$3,$4)
			ON CONFLICT (company_id) DO UPDATE SET jkk_rate=EXCLUDED.jkk_rate, kes_wage_cap=EXCLUDED.kes_wage_cap, jp_wage_cap=EXCLUDED.jp_wage_cap, updated_at=now()`,
			companyID, in.JKKRate, in.KesWageCap, in.JPWageCap); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "payroll.bpjs_settings.set", "bpjs_settings", companyID.String(),
			map[string]any{"jkk_rate": in.JKKRate, "kes_wage_cap": in.KesWageCap, "jp_wage_cap": in.JPWageCap})
	})
	if err != nil {
		return BPJSSettings{}, err
	}
	return in, nil
}
