package kpi

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/validate"
)

type Service struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

func isUnique(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// ---- Indikator ----

const indicatorSelect = `SELECT i.id, i.code, i.name, COALESCE(i.unit,''), i.weight, i.is_active, i.target::float8, i.direction, i.source,
	i.department_id, COALESCE(d.name,''), i.position_id, COALESCE(p.name,''), i.created_at, i.updated_at
	FROM kpi_indicators i LEFT JOIN departments d ON d.id=i.department_id LEFT JOIN positions p ON p.id=i.position_id WHERE i.company_id=$1`

func scanIndicator(row pgx.Row) (Indicator, error) {
	var x Indicator
	err := row.Scan(&x.ID, &x.Code, &x.Name, &x.Unit, &x.Weight, &x.IsActive, &x.Target, &x.Direction, &x.Source,
		&x.DepartmentID, &x.DepartmentName, &x.PositionID, &x.PositionName, &x.CreatedAt, &x.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return x, ErrNotFound
	}
	return x, err
}

func getIndicatorTx(ctx context.Context, tx pgx.Tx, companyID, id uuid.UUID) (Indicator, error) {
	return scanIndicator(tx.QueryRow(ctx, indicatorSelect+` AND i.id=$2`, companyID, id))
}

func listIndicatorsTx(ctx context.Context, tx pgx.Tx, companyID uuid.UUID) ([]Indicator, error) {
	return collect(ctx, tx, func(row pgx.CollectableRow) (Indicator, error) { return scanIndicator(row) },
		indicatorSelect+` ORDER BY i.is_active DESC, i.name`, companyID)
}

func (s *Service) ListIndicators(ctx context.Context, companyID uuid.UUID) ([]Indicator, error) {
	var out []Indicator
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var err error
		out, err = listIndicatorsTx(ctx, tx, companyID)
		return err
	})
	return out, err
}

// checkScope: departemen/jabatan harus milik perusahaan ini (FK tidak mengenal tenant).
func checkScope(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, in IndicatorInput) error {
	var dept, pos bool
	if err := tx.QueryRow(ctx, `SELECT $2::uuid IS NULL OR EXISTS (SELECT 1 FROM departments WHERE company_id=$1 AND id=$2),
		$3::uuid IS NULL OR EXISTS (SELECT 1 FROM positions WHERE company_id=$1 AND id=$3)`, companyID, in.DepartmentID, in.PositionID).Scan(&dept, &pos); err != nil {
		return err
	}
	e := validate.Errors{}
	if !dept {
		e.Add("department_id", "tidak ditemukan")
	}
	if !pos {
		e.Add("position_id", "tidak ditemukan")
	}
	if !e.OK() {
		return &InputError{Fields: e}
	}
	return nil
}

func (s *Service) CreateIndicator(ctx context.Context, companyID, accountID uuid.UUID, in IndicatorInput) (Indicator, error) {
	normalizeIndicator(&in)
	if e := validateIndicator(in); !e.OK() {
		return Indicator{}, &InputError{Fields: e}
	}
	active := true
	if in.IsActive != nil {
		active = *in.IsActive
	}
	var out Indicator
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if err := checkScope(ctx, tx, companyID, in); err != nil {
			return err
		}
		var id uuid.UUID
		err := tx.QueryRow(ctx, `INSERT INTO kpi_indicators (company_id, code, name, unit, weight, is_active, target, direction, source, department_id, position_id)
			VALUES ($1,$2,$3,NULLIF($4,''),$5,$6,$7::float8,$8,$9,$10,$11) RETURNING id`,
			companyID, in.Code, in.Name, in.Unit, in.Weight, active, in.Target, in.Direction, in.Source, in.DepartmentID, in.PositionID).Scan(&id)
		if isUnique(err) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		out, err = getIndicatorTx(ctx, tx, companyID, id)
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "kpi.indicator.create", "kpi_indicator", id.String(), map[string]any{"code": out.Code, "name": out.Name})
	})
	return out, err
}

func (s *Service) UpdateIndicator(ctx context.Context, companyID, accountID, id uuid.UUID, in IndicatorInput) (Indicator, error) {
	normalizeIndicator(&in)
	if e := validateIndicator(in); !e.OK() {
		return Indicator{}, &InputError{Fields: e}
	}
	var out Indicator
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		cur, err := getIndicatorTx(ctx, tx, companyID, id)
		if err != nil {
			return err
		}
		if err := checkScope(ctx, tx, companyID, in); err != nil {
			return err
		}
		active := cur.IsActive
		if in.IsActive != nil {
			active = *in.IsActive
		}
		_, err = tx.Exec(ctx, `UPDATE kpi_indicators SET code=$3, name=$4, unit=NULLIF($5,''), weight=$6, is_active=$7,
			target=$8::float8, direction=$9, source=$10, department_id=$11, position_id=$12, updated_at=now()
			WHERE company_id=$1 AND id=$2`, companyID, id, in.Code, in.Name, in.Unit, in.Weight, active, in.Target, in.Direction, in.Source, in.DepartmentID, in.PositionID)
		if isUnique(err) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		out, err = getIndicatorTx(ctx, tx, companyID, id)
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "kpi.indicator.update", "kpi_indicator", id.String(), map[string]any{"code": out.Code, "name": out.Name})
	})
	return out, err
}

func (s *Service) DeleteIndicator(ctx context.Context, companyID, accountID, id uuid.UUID) error {
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if _, err := getIndicatorTx(ctx, tx, companyID, id); err != nil {
			return err
		}
		var inUse bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM kpi_evaluation_items WHERE company_id=$1 AND indicator_id=$2)`, companyID, id).Scan(&inUse); err != nil {
			return err
		}
		if inUse {
			return ErrInUse
		}
		if _, err := tx.Exec(ctx, `DELETE FROM kpi_indicators WHERE company_id=$1 AND id=$2`, companyID, id); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "kpi.indicator.delete", "kpi_indicator", id.String(), nil)
	})
}

// ---- Penilaian ----

const evalCols = `e.id, e.employee_id, COALESCE(emp.name,''), COALESCE(emp.employee_no,''), e.period,
	e.total_score::float8, e.grade, COALESCE(e.note,''), e.created_at, e.updated_at`
const evalFrom = ` FROM kpi_evaluations e LEFT JOIN employees emp ON emp.id=e.employee_id AND emp.company_id=e.company_id`

func scanEvaluation(row pgx.Row) (Evaluation, error) {
	var x Evaluation
	err := row.Scan(&x.ID, &x.EmployeeID, &x.EmployeeName, &x.EmployeeNo, &x.Period, &x.TotalScore, &x.Grade, &x.Note, &x.CreatedAt, &x.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return x, ErrEvalNotFound
	}
	return x, err
}

func getEvaluationTx(ctx context.Context, tx pgx.Tx, companyID, id uuid.UUID) (Evaluation, error) {
	ev, err := scanEvaluation(tx.QueryRow(ctx, `SELECT `+evalCols+evalFrom+` WHERE e.company_id=$1 AND e.id=$2`, companyID, id))
	if err != nil {
		return ev, err
	}
	ev.Items = []EvaluationItem{}
	rows, err := tx.Query(ctx, `SELECT id, indicator_id, indicator_name, COALESCE(unit,''), weight, target::float8, actual::float8, direction, source, score, COALESCE(note,'')
		FROM kpi_evaluation_items WHERE company_id=$1 AND evaluation_id=$2 ORDER BY created_at, id`, companyID, id)
	if err != nil {
		return ev, err
	}
	defer rows.Close()
	for rows.Next() {
		var it EvaluationItem
		if err := rows.Scan(&it.ID, &it.IndicatorID, &it.IndicatorName, &it.Unit, &it.Weight, &it.Target, &it.Actual, &it.Direction, &it.Source, &it.Score, &it.Note); err != nil {
			return ev, err
		}
		ev.Items = append(ev.Items, it)
	}
	return ev, rows.Err()
}

// ListEvaluations: ringkasan penilaian (tanpa rincian indikator); filter opsional karyawan dan periode.
func (s *Service) ListEvaluations(ctx context.Context, companyID uuid.UUID, employeeID *uuid.UUID, period string) ([]Evaluation, error) {
	out := []Evaluation{}
	period = strings.TrimSpace(period)
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+evalCols+evalFrom+`
			WHERE e.company_id=$1 AND ($2::uuid IS NULL OR e.employee_id=$2) AND ($3='' OR lower(e.period)=lower($3))
			ORDER BY e.period DESC, emp.name, e.created_at DESC LIMIT 500`, companyID, employeeID, period)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			ev, err := scanEvaluation(rows)
			if err != nil {
				return err
			}
			out = append(out, ev)
		}
		return rows.Err()
	})
	return out, err
}

// MyEvaluations: 12 penilaian terbaru satu karyawan beserta rinciannya (ESS mobile).
func (s *Service) MyEvaluations(ctx context.Context, companyID, employeeID uuid.UUID) ([]Evaluation, error) {
	out := []Evaluation{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		ids, err := collect(ctx, tx, pgx.RowTo[uuid.UUID], `SELECT id FROM kpi_evaluations WHERE company_id=$1 AND employee_id=$2
			ORDER BY period DESC LIMIT 12`, companyID, employeeID)
		if err != nil {
			return err
		}
		for _, id := range ids {
			ev, err := getEvaluationTx(ctx, tx, companyID, id)
			if err != nil {
				return err
			}
			out = append(out, ev)
		}
		return nil
	})
	return out, err
}

func (s *Service) GetEvaluation(ctx context.Context, companyID, id uuid.UUID) (Evaluation, error) {
	var out Evaluation
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var err error
		out, err = getEvaluationTx(ctx, tx, companyID, id)
		return err
	})
	return out, err
}

func validateEvaluationInput(in *EvaluationInput, creating bool) validate.Errors {
	in.Period = strings.ToUpper(strings.TrimSpace(in.Period))
	in.Note = strings.TrimSpace(in.Note)
	e := validate.Errors{}
	if creating {
		if in.EmployeeID == nil || *in.EmployeeID == uuid.Nil {
			e.Add("employee_id", "wajib diisi")
		}
		validate.Required(e, "period", in.Period)
		validate.MaxLen(e, "period", in.Period, 20)
		if in.Period != "" && strings.ContainsAny(in.Period, " \t\n") {
			e.Add("period", "tidak boleh berisi spasi")
		}
	}
	validate.MaxLen(e, "note", in.Note, 500)
	if len(in.Items) == 0 {
		e.Add("items", "minimal satu indikator")
	}
	if len(in.Items) > 50 {
		e.Add("items", "maksimal 50 indikator")
	}
	seen := map[uuid.UUID]bool{}
	for i := range in.Items {
		it := &in.Items[i]
		it.Note = strings.TrimSpace(it.Note)
		if it.IndicatorID == uuid.Nil {
			e.Add(fmt.Sprintf("items[%d].indicator_id", i), "wajib diisi")
			continue
		}
		if seen[it.IndicatorID] {
			e.Add(fmt.Sprintf("items[%d].indicator_id", i), "indikator ganda")
		}
		seen[it.IndicatorID] = true
		if it.Score < 0 || it.Score > 100 {
			e.Add(fmt.Sprintf("items[%d].score", i), "pilih 0–100")
		}
		if it.Actual != nil && (*it.Actual < 0 || *it.Actual > maxValue) {
			e.Add(fmt.Sprintf("items[%d].actual", i), "di luar rentang")
		}
		validate.MaxLen(e, fmt.Sprintf("items[%d].note", i), it.Note, 200)
	}
	return e
}

func gradeOf(total float64) string {
	switch {
	case total >= 90:
		return "A"
	case total >= 80:
		return "B"
	case total >= 70:
		return "C"
	default:
		return "D"
	}
}

// prepareItems menyusun rincian dan rata-rata berbobot. Indikator yang sudah ada di penilaian (existing) memakai
// salinan definisinya (nama, bobot, target), jadi nilai lama tidak bergeser bila master diubah atau dinonaktifkan.
func prepareItems(ctx context.Context, tx pgx.Tx, companyID, employeeID uuid.UUID, period string, inputs []EvaluationItemInput, existing []EvaluationItem) ([]EvaluationItem, float64, string, error) {
	defs := map[uuid.UUID]EvaluationItem{}
	inactive := map[uuid.UUID]bool{}
	inds, err := listIndicatorsTx(ctx, tx, companyID)
	if err != nil {
		return nil, 0, "", err
	}
	for _, x := range inds {
		defs[x.ID], inactive[x.ID] = x.item(), !x.IsActive
	}
	for _, it := range existing {
		if it.IndicatorID != nil {
			defs[*it.IndicatorID], inactive[*it.IndicatorID] = it, false
		}
	}
	auto, err := autoActuals(ctx, tx, companyID, employeeID, period)
	if err != nil {
		return nil, 0, "", err
	}
	bad := func(i int, field, msg string) error {
		return &InputError{Fields: validate.Errors{fmt.Sprintf("items[%d].%s", i, field): msg}}
	}
	items := make([]EvaluationItem, 0, len(inputs))
	var sumScore, sumWeight float64
	for i, in := range inputs {
		it, ok := defs[in.IndicatorID]
		if !ok {
			return nil, 0, "", bad(i, "indicator_id", "indikator tidak ditemukan di perusahaan ini")
		}
		if inactive[in.IndicatorID] {
			return nil, 0, "", bad(i, "indicator_id", "indikator nonaktif")
		}
		it.Note, it.Score = in.Note, in.Score
		if it.Target != nil {
			if v, ok := auto[it.Source]; ok {
				it.Actual = &v
			} else if it.Source == "manual" {
				it.Actual = in.Actual
			} // otomatis tanpa data: pertahankan realisasi yang tersimpan
			if it.Actual == nil {
				return nil, 0, "", bad(i, "actual", "realisasi "+it.IndicatorName+" belum ada")
			}
			it.Score = scoreOf(*it.Actual, *it.Target, it.Direction)
		}
		items = append(items, it)
		sumScore += float64(it.Score) * float64(it.Weight)
		sumWeight += float64(it.Weight)
	}
	total := math.Round(sumScore/sumWeight*100) / 100
	return items, total, gradeOf(total), nil
}

func insertItems(ctx context.Context, tx pgx.Tx, companyID, evalID uuid.UUID, items []EvaluationItem) error {
	for _, it := range items {
		if _, err := tx.Exec(ctx, `INSERT INTO kpi_evaluation_items (company_id, evaluation_id, indicator_id, indicator_name, unit, weight, target, actual, direction, source, score, note)
			VALUES ($1,$2,$3,$4,NULLIF($5,''),$6,$7::float8,$8::float8,$9,$10,$11,NULLIF($12,''))`,
			companyID, evalID, it.IndicatorID, it.IndicatorName, it.Unit, it.Weight, it.Target, it.Actual, it.Direction, it.Source, it.Score, it.Note); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) CreateEvaluation(ctx context.Context, companyID, accountID uuid.UUID, in EvaluationInput) (Evaluation, error) {
	if e := validateEvaluationInput(&in, true); !e.OK() {
		return Evaluation{}, &InputError{Fields: e}
	}
	var out Evaluation
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM employees WHERE company_id=$1 AND id=$2)`, companyID, *in.EmployeeID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrEmployeeNotFound
		}
		items, total, grade, err := prepareItems(ctx, tx, companyID, *in.EmployeeID, in.Period, in.Items, nil)
		if err != nil {
			return err
		}
		var id uuid.UUID
		err = tx.QueryRow(ctx, `INSERT INTO kpi_evaluations (company_id, employee_id, period, total_score, grade, note, created_by, updated_by)
			VALUES ($1,$2,$3,$4::numeric,$5,NULLIF($6,''),$7,$7) RETURNING id`,
			companyID, *in.EmployeeID, in.Period, strconv.FormatFloat(total, 'f', 2, 64), grade, in.Note, accountID).Scan(&id)
		if isUnique(err) {
			return ErrEvalConflict
		}
		if err != nil {
			return err
		}
		if err := insertItems(ctx, tx, companyID, id, items); err != nil {
			return err
		}
		out, err = getEvaluationTx(ctx, tx, companyID, id)
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "kpi.evaluation.create", "kpi_evaluation", id.String(),
			map[string]any{"employee_id": out.EmployeeID, "period": out.Period, "total_score": out.TotalScore, "grade": out.Grade})
	})
	return out, err
}

func (s *Service) UpdateEvaluation(ctx context.Context, companyID, accountID, id uuid.UUID, in EvaluationInput) (Evaluation, error) {
	if e := validateEvaluationInput(&in, false); !e.OK() {
		return Evaluation{}, &InputError{Fields: e}
	}
	var out Evaluation
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM kpi_evaluations WHERE company_id=$1 AND id=$2 FOR UPDATE`, companyID, id); err != nil {
			return err
		}
		cur, err := getEvaluationTx(ctx, tx, companyID, id)
		if err != nil {
			return err
		}
		items, total, grade, err := prepareItems(ctx, tx, companyID, cur.EmployeeID, cur.Period, in.Items, cur.Items)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM kpi_evaluation_items WHERE company_id=$1 AND evaluation_id=$2`, companyID, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE kpi_evaluations SET total_score=$3::numeric, grade=$4, note=NULLIF($5,''), updated_by=$6, updated_at=now()
			WHERE company_id=$1 AND id=$2`, companyID, id, strconv.FormatFloat(total, 'f', 2, 64), grade, in.Note, accountID); err != nil {
			return err
		}
		if err := insertItems(ctx, tx, companyID, id, items); err != nil {
			return err
		}
		out, err = getEvaluationTx(ctx, tx, companyID, id)
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "kpi.evaluation.update", "kpi_evaluation", id.String(),
			map[string]any{"employee_id": out.EmployeeID, "period": out.Period, "total_score": out.TotalScore, "grade": out.Grade})
	})
	return out, err
}

func (s *Service) DeleteEvaluation(ctx context.Context, companyID, accountID, id uuid.UUID) error {
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var empID uuid.UUID
		var period string
		err := tx.QueryRow(ctx, `DELETE FROM kpi_evaluations WHERE company_id=$1 AND id=$2 RETURNING employee_id, period`, companyID, id).Scan(&empID, &period)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrEvalNotFound
		}
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "kpi.evaluation.delete", "kpi_evaluation", id.String(),
			map[string]any{"employee_id": empID, "period": period})
	})
}
