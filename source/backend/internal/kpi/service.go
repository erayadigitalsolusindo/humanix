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

const indicatorCols = `id, code, name, COALESCE(unit,''), weight, is_active, created_at, updated_at`

func scanIndicator(row pgx.Row) (Indicator, error) {
	var x Indicator
	err := row.Scan(&x.ID, &x.Code, &x.Name, &x.Unit, &x.Weight, &x.IsActive, &x.CreatedAt, &x.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return x, ErrNotFound
	}
	return x, err
}

func getIndicatorTx(ctx context.Context, tx pgx.Tx, companyID, id uuid.UUID) (Indicator, error) {
	return scanIndicator(tx.QueryRow(ctx, `SELECT `+indicatorCols+` FROM kpi_indicators WHERE company_id=$1 AND id=$2`, companyID, id))
}

func (s *Service) ListIndicators(ctx context.Context, companyID uuid.UUID) ([]Indicator, error) {
	out := []Indicator{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+indicatorCols+` FROM kpi_indicators WHERE company_id=$1 ORDER BY is_active DESC, name`, companyID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			x, err := scanIndicator(rows)
			if err != nil {
				return err
			}
			out = append(out, x)
		}
		return rows.Err()
	})
	return out, err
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
		var id uuid.UUID
		err := tx.QueryRow(ctx, `INSERT INTO kpi_indicators (company_id, code, name, unit, weight, is_active)
			VALUES ($1,$2,$3,NULLIF($4,''),$5,$6) RETURNING id`,
			companyID, in.Code, in.Name, in.Unit, in.Weight, active).Scan(&id)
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
		active := cur.IsActive
		if in.IsActive != nil {
			active = *in.IsActive
		}
		_, err = tx.Exec(ctx, `UPDATE kpi_indicators SET code=$3, name=$4, unit=NULLIF($5,''), weight=$6, is_active=$7, updated_at=now()
			WHERE company_id=$1 AND id=$2`, companyID, id, in.Code, in.Name, in.Unit, in.Weight, active)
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
	rows, err := tx.Query(ctx, `SELECT id, indicator_id, indicator_name, weight, score, COALESCE(note,'')
		FROM kpi_evaluation_items WHERE company_id=$1 AND evaluation_id=$2 ORDER BY created_at, id`, companyID, id)
	if err != nil {
		return ev, err
	}
	defer rows.Close()
	for rows.Next() {
		var it EvaluationItem
		if err := rows.Scan(&it.ID, &it.IndicatorID, &it.IndicatorName, &it.Weight, &it.Score, &it.Note); err != nil {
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
	in.Period = strings.TrimSpace(in.Period)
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

// prepareItems memvalidasi indikator terhadap master dan menghitung rata-rata berbobot.
// allowInactive berisi indikator nonaktif yang sudah ada pada penilaian saat diubah:
// indikator itu tetap boleh dipakai agar penilaian lama bisa diperbaiki setelah indikator dinonaktifkan.
func prepareItems(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, inputs []EvaluationItemInput, allowInactive map[uuid.UUID]bool) ([]EvaluationItem, float64, string, error) {
	ids := make([]uuid.UUID, len(inputs))
	for i, it := range inputs {
		ids[i] = it.IndicatorID
	}
	type master struct {
		name   string
		weight int
		active bool
	}
	m := map[uuid.UUID]master{}
	rows, err := tx.Query(ctx, `SELECT id, name, weight, is_active FROM kpi_indicators WHERE company_id=$1 AND id = ANY($2)`, companyID, ids)
	if err != nil {
		return nil, 0, "", err
	}
	for rows.Next() {
		var id uuid.UUID
		var x master
		if err := rows.Scan(&id, &x.name, &x.weight, &x.active); err != nil {
			rows.Close()
			return nil, 0, "", err
		}
		m[id] = x
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, 0, "", err
	}
	items := make([]EvaluationItem, 0, len(inputs))
	var sumScore, sumWeight float64
	for i, it := range inputs {
		ind, ok := m[it.IndicatorID]
		if !ok {
			return nil, 0, "", &InputError{Fields: validate.Errors{fmt.Sprintf("items[%d].indicator_id", i): "indikator tidak ditemukan di perusahaan ini"}}
		}
		if !ind.active && !allowInactive[it.IndicatorID] {
			return nil, 0, "", &InputError{Fields: validate.Errors{fmt.Sprintf("items[%d].indicator_id", i): "indikator nonaktif"}}
		}
		items = append(items, EvaluationItem{
			IndicatorID:   &it.IndicatorID,
			IndicatorName: ind.name,
			Weight:        ind.weight,
			Score:         it.Score,
			Note:          it.Note,
		})
		sumScore += float64(it.Score) * float64(ind.weight)
		sumWeight += float64(ind.weight)
	}
	total := math.Round(sumScore/sumWeight*100) / 100
	return items, total, gradeOf(total), nil
}

func insertItems(ctx context.Context, tx pgx.Tx, companyID, evalID uuid.UUID, items []EvaluationItem) error {
	for _, it := range items {
		if _, err := tx.Exec(ctx, `INSERT INTO kpi_evaluation_items (company_id, evaluation_id, indicator_id, indicator_name, weight, score, note)
			VALUES ($1,$2,$3,$4,$5,$6,NULLIF($7,''))`, companyID, evalID, it.IndicatorID, it.IndicatorName, it.Weight, it.Score, it.Note); err != nil {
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
		items, total, grade, err := prepareItems(ctx, tx, companyID, in.Items, nil)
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
		var period string
		err := tx.QueryRow(ctx, `SELECT period FROM kpi_evaluations WHERE company_id=$1 AND id=$2 FOR UPDATE`, companyID, id).Scan(&period)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrEvalNotFound
		}
		if err != nil {
			return err
		}
		// Indikator nonaktif yang sudah tercatat di penilaian ini tetap boleh disimpan ulang.
		allowInactive := map[uuid.UUID]bool{}
		rows, err := tx.Query(ctx, `SELECT indicator_id FROM kpi_evaluation_items
			WHERE company_id=$1 AND evaluation_id=$2 AND indicator_id IS NOT NULL`, companyID, id)
		if err != nil {
			return err
		}
		for rows.Next() {
			var indID uuid.UUID
			if err := rows.Scan(&indID); err != nil {
				rows.Close()
				return err
			}
			allowInactive[indID] = true
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		items, total, grade, err := prepareItems(ctx, tx, companyID, in.Items, allowInactive)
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
