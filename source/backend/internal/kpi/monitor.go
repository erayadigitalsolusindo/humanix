package kpi

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/clock"
	"eraya-hr/backend/internal/platform/httpx"
	"eraya-hr/backend/internal/platform/table"
)

// autoActuals menghitung realisasi (persen) indikator otomatis satu karyawan sampai kemarin; sumber tanpa data tidak dimuat.
// Kehadiran memakai aturan yang sama dengan potongan alpa payroll: hari kerja shift di luar libur dan cuti sehari/setengah hari.
func autoActuals(ctx context.Context, tx pgx.Tx, companyID, employeeID uuid.UUID, period string) (map[string]float64, error) {
	out := map[string]float64{}
	s, ok := parsePeriod(period)
	if !ok {
		return out, nil
	}
	end := s.to().Format(time.DateOnly)
	if y := clock.DateIn(clock.Now().AddDate(0, 0, -1), clock.Jakarta()); y < end {
		end = y
	}
	var workdays, present, onTime, due, done int
	err := tx.QueryRow(ctx, `WITH e AS (
			SELECT e.id, GREATEST(e.join_date, $3::date) AS d1,
				LEAST($4::date, CASE WHEN e.status <> 'active' THEN COALESCE(e.end_date, e.updated_at::date) END) AS d2,
				COALESCE(sh.work_days, '{1,2,3,4,5}'::smallint[]) AS wd
			FROM employees e LEFT JOIN shifts sh ON sh.id=e.shift_id WHERE e.company_id=$1 AND e.id=$2
		), w AS (
			SELECT count(*) AS n FROM e, generate_series(e.d1::timestamp, e.d2::timestamp, interval '1 day') d
			WHERE EXTRACT(ISODOW FROM d)::int = ANY(e.wd)
				AND NOT EXISTS (SELECT 1 FROM holidays h WHERE h.company_id=$1 AND h.date=d::date)
				AND NOT EXISTS (SELECT 1 FROM leave_requests l WHERE l.company_id=$1 AND l.employee_id=e.id AND l.status='approved'
					AND l.duration NOT IN ('late_arrival','early_leave') AND d::date BETWEEN l.start_date AND l.end_date)
		), a AS (
			SELECT count(*) AS n, count(*) FILTER (WHERE r.late_minutes = 0) AS ok FROM e
			JOIN attendance_records r ON r.company_id=$1 AND r.employee_id=e.id AND r.date BETWEEN e.d1 AND e.d2 AND r.check_in_at IS NOT NULL
		), t AS (
			SELECT count(*) AS n, count(*) FILTER (WHERE k.status='done') AS ok FROM e
			JOIN tasks k ON k.company_id=$1 AND k.assigned_employee_id=e.id AND k.due_date BETWEEN e.d1 AND e.d2
		) SELECT w.n, a.n, a.ok, t.n, t.ok FROM w, a, t`,
		companyID, employeeID, s.from.Format(time.DateOnly), end).Scan(&workdays, &present, &onTime, &due, &done)
	if err != nil {
		return nil, err
	}
	pct := func(source string, n, of int) {
		if of > 0 {
			out[source] = math.Round(float64(min(n, of))/float64(of)*10000) / 100
		}
	}
	pct("attendance", present, workdays)
	pct("punctuality", onTime, present)
	pct("tasks", done, due)
	return out, nil
}

// FormItems: indikator aktif yang berlaku untuk departemen/jabatan karyawan, dengan realisasi otomatis bila ada datanya.
func (s *Service) FormItems(ctx context.Context, companyID, employeeID uuid.UUID, period string) ([]EvaluationItem, error) {
	out := []EvaluationItem{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var dept, pos *uuid.UUID
		err := tx.QueryRow(ctx, `SELECT department_id, position_id FROM employees WHERE company_id=$1 AND id=$2`, companyID, employeeID).Scan(&dept, &pos)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrEmployeeNotFound
		}
		if err != nil {
			return err
		}
		auto, err := autoActuals(ctx, tx, companyID, employeeID, strings.TrimSpace(period))
		if err != nil {
			return err
		}
		inds, err := listIndicatorsTx(ctx, tx, companyID)
		if err != nil {
			return err
		}
		applies := func(want, have *uuid.UUID) bool { return want == nil || (have != nil && *want == *have) }
		for _, x := range inds {
			if !x.IsActive || !applies(x.DepartmentID, dept) || !applies(x.PositionID, pos) {
				continue
			}
			it := x.item()
			if v, ok := auto[x.Source]; ok {
				it.Actual, it.Score = &v, scoreOf(v, *x.Target, x.Direction)
			}
			out = append(out, it)
		}
		return nil
	})
	return out, err
}

type Ref struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type EmployeeScore struct {
	EmployeeID    uuid.UUID  `json:"employee_id"`
	EmployeeNo    string     `json:"employee_no"`
	Name          string     `json:"name"`
	Department    string     `json:"department"`
	Position      string     `json:"position"`
	EvaluationID  *uuid.UUID `json:"evaluation_id"`
	Score         *float64   `json:"score"`
	Grade         string     `json:"grade"`
	PreviousScore *float64   `json:"previous_score"`
}

type Average struct {
	Name    string   `json:"name"`
	Average *float64 `json:"average"`
	Count   int      `json:"count"`
}

// Summary: pemantauan KPI satu periode. Employees memuat juga karyawan aktif yang belum dinilai (evaluation_id null).
type Summary struct {
	Period      string          `json:"period"`
	Periods     []string        `json:"periods"`
	Departments []Ref           `json:"departments"`
	Positions   []Ref           `json:"positions"`
	Employees   []EmployeeScore `json:"employees"`
	Trend       []Average       `json:"trend"`
	Indicators  []Average       `json:"indicators"`
}

const trendPeriods = 6

// Monitor: period kosong = periode penilaian terakhir, atau bulan berjalan bila belum ada penilaian.
func (s *Service) Monitor(ctx context.Context, companyID uuid.UUID, period string, departmentID *uuid.UUID) (Summary, error) {
	out := Summary{Period: strings.ToUpper(strings.TrimSpace(period))}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var err error
		if out.Period == "" {
			err = tx.QueryRow(ctx, `SELECT upper(period) FROM kpi_evaluations WHERE company_id=$1 ORDER BY created_at DESC LIMIT 1`, companyID).Scan(&out.Period)
			if errors.Is(err, pgx.ErrNoRows) {
				out.Period = clock.Now().In(clock.Jakarta()).Format("2006-01")
			} else if err != nil {
				return err
			}
		}
		if out.Periods, err = collect(ctx, tx, pgx.RowTo[string], `SELECT DISTINCT upper(period) FROM kpi_evaluations WHERE company_id=$1 ORDER BY 1 DESC`, companyID); err != nil {
			return err
		}
		if out.Departments, err = collect(ctx, tx, pgx.RowToStructByPos[Ref], `SELECT id, name FROM departments WHERE company_id=$1 AND is_active ORDER BY name`, companyID); err != nil {
			return err
		}
		if out.Positions, err = collect(ctx, tx, pgx.RowToStructByPos[Ref], `SELECT id, name FROM positions WHERE company_id=$1 AND is_active ORDER BY name`, companyID); err != nil {
			return err
		}

		labels := []string{}
		var previous string
		var until *string // karyawan yang bergabung setelah periode tidak dihitung "belum dinilai"
		if sp, ok := parsePeriod(out.Period); ok {
			for i := trendPeriods - 1; i >= 0; i-- {
				labels = append(labels, sp.shift(-i).String())
			}
			previous = sp.shift(-1).String()
			end := sp.to().Format(time.DateOnly)
			until = &end
		}
		if out.Employees, err = collect(ctx, tx, pgx.RowToStructByPos[EmployeeScore], `SELECT e.id, e.employee_no, e.name, COALESCE(d.name,''), COALESCE(p.name,''),
				ev.id, ev.total_score::float8, COALESCE(ev.grade,''), pv.total_score::float8
			FROM employees e
			LEFT JOIN departments d ON d.id=e.department_id
			LEFT JOIN positions p ON p.id=e.position_id
			LEFT JOIN kpi_evaluations ev ON ev.company_id=e.company_id AND ev.employee_id=e.id AND lower(ev.period)=lower($2)
			LEFT JOIN kpi_evaluations pv ON pv.company_id=e.company_id AND pv.employee_id=e.id AND lower(pv.period)=lower($3)
			WHERE e.company_id=$1 AND ($4::uuid IS NULL OR e.department_id=$4)
				AND (ev.id IS NOT NULL OR (e.status='active' AND ($5::date IS NULL OR e.join_date <= $5::date)))
			ORDER BY ev.total_score DESC NULLS LAST, e.name`, companyID, out.Period, previous, departmentID, until); err != nil {
			return err
		}
		if out.Trend, err = collect(ctx, tx, pgx.RowToStructByPos[Average], `SELECT l.p, avg(x.total_score)::float8, count(x.total_score)::int
			FROM unnest($2::text[]) WITH ORDINALITY l(p, n)
			LEFT JOIN (SELECT lower(ev.period) AS p, ev.total_score FROM kpi_evaluations ev JOIN employees e ON e.id=ev.employee_id
				WHERE ev.company_id=$1 AND ($3::uuid IS NULL OR e.department_id=$3)) x ON x.p=lower(l.p)
			GROUP BY l.p, l.n ORDER BY l.n`, companyID, labels, departmentID); err != nil {
			return err
		}
		out.Indicators, err = collect(ctx, tx, pgx.RowToStructByPos[Average], `SELECT it.indicator_name, avg(it.score)::float8, count(*)::int
			FROM kpi_evaluation_items it JOIN kpi_evaluations ev ON ev.id=it.evaluation_id JOIN employees e ON e.id=ev.employee_id
			WHERE it.company_id=$1 AND lower(ev.period)=lower($2) AND ($3::uuid IS NULL OR e.department_id=$3)
			GROUP BY it.indicator_name ORDER BY 2, 1`, companyID, out.Period, departmentID)
		return err
	})
	return out, err
}

func collect[T any](ctx context.Context, tx pgx.Tx, to pgx.RowToFunc[T], sql string, args ...any) ([]T, error) {
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, to)
}

func (h *Handler) form(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	employeeID, ok := queryUUID(r, "employee_id")
	if !ok || employeeID == nil {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "employee_id tidak valid.", nil)
		return
	}
	items, err := h.svc.FormItems(r.Context(), p.CompanyID, *employeeID, r.URL.Query().Get("period"))
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) monitor(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.From(r.Context())
	departmentID, ok := queryUUID(r, "department_id")
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "department_id tidak valid.", nil)
		return
	}
	res, err := h.svc.Monitor(r.Context(), p.CompanyID, r.URL.Query().Get("period"), departmentID)
	if err != nil {
		writeErr(w, err)
		return
	}
	format := r.URL.Query().Get("format")
	if format != "csv" && format != "xlsx" {
		httpx.JSON(w, http.StatusOK, res)
		return
	}
	num := func(v *float64) string {
		if v == nil {
			return ""
		}
		return strconv.FormatFloat(*v, 'f', 2, 64)
	}
	rows := make([][]string, len(res.Employees))
	for i, e := range res.Employees {
		rows[i] = []string{e.EmployeeNo, e.Name, e.Department, e.Position, res.Period, num(e.Score), e.Grade, num(e.PreviousScore)}
	}
	if err := table.Write(w, format, "kpi.csv", []string{"employee_no", "name", "department", "position", "period", "score", "grade", "previous_score"}, rows); err != nil {
		writeErr(w, err)
	}
}
