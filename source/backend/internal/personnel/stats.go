package personnel

// HR-ORG-09: statistik karyawan (demografi + tren headcount) untuk dasbor web.

import (
	"context"
	"net/http"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/httpx"
)

type Bucket struct {
	Key   string `json:"key"`
	Count int    `json:"count"`
}

type MonthPoint struct {
	Month     string `json:"month"`
	Headcount int    `json:"headcount"`
	Hires     int    `json:"hires"`
	Exits     int    `json:"exits"`
}

type Stats struct {
	AsOf             string       `json:"as_of"`
	Active           int          `json:"active"`
	Inactive         int          `json:"inactive"`
	Gender           []Bucket     `json:"gender"`
	Age              []Bucket     `json:"age"`
	Tenure           []Bucket     `json:"tenure"`
	EmploymentStatus []Bucket     `json:"employment_status"`
	Department       []Bucket     `json:"department"`
	Trend            []MonthPoint `json:"trend"`
	AvgAge           *float64     `json:"avg_age"`
	AvgTenureYears   float64      `json:"avg_tenure_years"`
}

func buckets(ctx context.Context, tx pgx.Tx, q string, args ...any) ([]Bucket, error) {
	rows, err := tx.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Bucket, error) {
		var b Bucket
		err := r.Scan(&b.Key, &b.Count)
		return b, err
	})
}

// exitDate: tanggal keluar = end_date, atau tanggal dinonaktifkan bila end_date kosong.
// shortcut: updated_at dipakai sebagai perkiraan tanggal nonaktif; ganti bila ada kolom tanggal keluar resmi.
const exitDate = `COALESCE(end_date, CASE WHEN status='inactive' THEN (updated_at AT TIME ZONE 'Asia/Jakarta')::date END)`

func (s *Service) Stats(ctx context.Context, companyID uuid.UUID, months int) (Stats, error) {
	today := today()
	st := Stats{AsOf: today}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE status='active'), count(*) FILTER (WHERE status<>'active'),
				avg(date_part('year', age($2::date, birth_date))) FILTER (WHERE status='active' AND birth_date IS NOT NULL),
				COALESCE(avg(($2::date - join_date) / 365.25) FILTER (WHERE status='active'), 0)
			FROM employees WHERE company_id=$1`, companyID, today).Scan(&st.Active, &st.Inactive, &st.AvgAge, &st.AvgTenureYears); err != nil {
			return err
		}
		var err error
		active := ` FROM employees WHERE company_id=$1 AND status='active' `
		if st.Gender, err = buckets(ctx, tx, `SELECT COALESCE(NULLIF(gender,''),'unknown'), count(*)`+active+`GROUP BY 1 ORDER BY 2 DESC`, companyID); err != nil {
			return err
		}
		if st.EmploymentStatus, err = buckets(ctx, tx, `SELECT employment_status, count(*)`+active+`GROUP BY 1 ORDER BY 2 DESC`, companyID); err != nil {
			return err
		}
		if st.Age, err = buckets(ctx, tx, `SELECT CASE WHEN birth_date IS NULL THEN 'unknown'
				WHEN a < 25 THEN '<25' WHEN a < 35 THEN '25-34' WHEN a < 45 THEN '35-44' WHEN a < 55 THEN '45-54' ELSE '55+' END k, count(*)
			FROM (SELECT birth_date, date_part('year', age($2::date, birth_date)) a`+active+`) x GROUP BY 1 ORDER BY 1`, companyID, today); err != nil {
			return err
		}
		if st.Tenure, err = buckets(ctx, tx, `SELECT CASE WHEN y < 1 THEN '<1' WHEN y < 3 THEN '1-3' WHEN y < 5 THEN '3-5' WHEN y < 10 THEN '5-10' ELSE '10+' END k, count(*)
			FROM (SELECT date_part('year', age($2::date, join_date)) y`+active+`) x GROUP BY 1 ORDER BY min(y)`, companyID, today); err != nil {
			return err
		}
		if st.Department, err = buckets(ctx, tx, `SELECT COALESCE(d.name,'Tanpa departemen'), count(*) FROM employees e LEFT JOIN departments d ON d.id=e.department_id
			WHERE e.company_id=$1 AND e.status='active' GROUP BY 1 ORDER BY 2 DESC, 1`, companyID); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT to_char(m,'YYYY-MM'),
				count(*) FILTER (WHERE e.join_date <= me AND (`+exitDate+` IS NULL OR `+exitDate+` > me)),
				count(*) FILTER (WHERE e.join_date BETWEEN m AND me),
				count(*) FILTER (WHERE `+exitDate+` BETWEEN m AND me)
			FROM generate_series(date_trunc('month', $2::date) - make_interval(months => $3 - 1), date_trunc('month', $2::date), interval '1 month') m
			CROSS JOIN LATERAL (SELECT (m + interval '1 month' - interval '1 day')::date me) x
			LEFT JOIN employees e ON e.company_id=$1
			GROUP BY m ORDER BY m`, companyID, today, months)
		if err != nil {
			return err
		}
		st.Trend, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (MonthPoint, error) {
			var p MonthPoint
			err := r.Scan(&p.Month, &p.Headcount, &p.Hires, &p.Exits)
			return p, err
		})
		return err
	})
	return st, err
}

func (h *Handler) stats(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	months := 12
	if n, err := strconv.Atoi(r.URL.Query().Get("months")); err == nil && n >= 1 && n <= 36 {
		months = n
	}
	st, err := h.svc.Stats(r.Context(), p.CompanyID, months)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, st)
}
