package recruitment

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/employee"
	"eraya-hr/backend/internal/platform/clock"
	"eraya-hr/backend/internal/platform/validate"
)

type Service struct {
	pool *pgxpool.Pool
	emp  *employee.Service
}

func New(pool *pgxpool.Pool, emp *employee.Service) *Service { return &Service{pool: pool, emp: emp} }

func isUnique(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func today() string { return clock.DateIn(clock.Now(), clock.Jakarta()) }

// ---- Lowongan ----

const vacancyCols = `v.id, v.title, v.department_id, COALESCE(d.name,''), v.position_id, COALESCE(p.name,''),
	v.employment_status, COALESCE(v.description,''), v.headcount, v.status,
	to_char(v.opened_at,'YYYY-MM-DD'), to_char(v.closed_at,'YYYY-MM-DD'),
	(SELECT count(*) FROM recruitment_applicants a WHERE a.company_id=v.company_id AND a.vacancy_id=v.id),
	v.created_at, v.updated_at`

const vacancyFrom = ` FROM recruitment_vacancies v
	LEFT JOIN departments d ON d.company_id=v.company_id AND d.id=v.department_id
	LEFT JOIN positions p ON p.company_id=v.company_id AND p.id=v.position_id`

func scanVacancy(row pgx.Row) (Vacancy, error) {
	var x Vacancy
	var closed *string
	err := row.Scan(&x.ID, &x.Title, &x.DepartmentID, &x.DepartmentName, &x.PositionID, &x.PositionName,
		&x.EmploymentStatus, &x.Description, &x.Headcount, &x.Status, &x.OpenedAt, &closed, &x.ApplicantCount,
		&x.CreatedAt, &x.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return x, ErrNotFound
	}
	x.ClosedAt = closed
	return x, err
}

func getVacancyTx(ctx context.Context, tx pgx.Tx, companyID, id uuid.UUID) (Vacancy, error) {
	return scanVacancy(tx.QueryRow(ctx, `SELECT `+vacancyCols+vacancyFrom+` WHERE v.company_id=$1 AND v.id=$2`, companyID, id))
}

func (s *Service) ListVacancies(ctx context.Context, companyID uuid.UUID, status, search string) ([]Vacancy, error) {
	out := []Vacancy{}
	status = strings.ToLower(strings.TrimSpace(status))
	search = strings.TrimSpace(search)
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+vacancyCols+vacancyFrom+`
			WHERE v.company_id=$1 AND ($2='' OR v.status=$2) AND ($3='' OR v.title ILIKE '%'||$3||'%')
			ORDER BY (v.status='open') DESC, v.opened_at DESC, v.created_at DESC LIMIT 300`, companyID, status, search)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			x, err := scanVacancy(rows)
			if err != nil {
				return err
			}
			out = append(out, x)
		}
		return rows.Err()
	})
	return out, err
}

func validateVacancyRefs(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, in VacancyInput) error {
	checks := []struct {
		sql   string
		id    *uuid.UUID
		field string
	}{
		{`SELECT EXISTS (SELECT 1 FROM departments WHERE company_id=$1 AND id=$2)`, in.DepartmentID, "department_id"},
		{`SELECT EXISTS (SELECT 1 FROM positions WHERE company_id=$1 AND id=$2)`, in.PositionID, "position_id"},
	}
	for _, c := range checks {
		if c.id == nil {
			continue
		}
		var ok bool
		if err := tx.QueryRow(ctx, c.sql, companyID, *c.id).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return &InputError{Fields: validate.Errors{c.field: "tidak ditemukan di perusahaan ini"}}
		}
	}
	return nil
}

func (s *Service) CreateVacancy(ctx context.Context, companyID, accountID uuid.UUID, in VacancyInput) (Vacancy, error) {
	normalizeVacancy(&in, today())
	if e := validateVacancy(in); !e.OK() {
		return Vacancy{}, &InputError{Fields: e}
	}
	var out Vacancy
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if err := validateVacancyRefs(ctx, tx, companyID, in); err != nil {
			return err
		}
		var id uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO recruitment_vacancies
			(company_id, title, department_id, position_id, employment_status, description, headcount, status, opened_at, closed_at, created_by)
			VALUES ($1,$2,$3,$4,$5,NULLIF($6,''),$7,$8,$9::date,NULLIF($10,'')::date,$11) RETURNING id`,
			companyID, in.Title, in.DepartmentID, in.PositionID, in.EmploymentStatus, in.Description, in.Headcount, in.Status, in.OpenedAt, in.ClosedAt, accountID).Scan(&id); err != nil {
			return err
		}
		var err error
		out, err = getVacancyTx(ctx, tx, companyID, id)
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "recruitment.vacancy.create", "recruitment_vacancy", id.String(),
			map[string]any{"title": out.Title, "status": out.Status})
	})
	return out, err
}

func (s *Service) UpdateVacancy(ctx context.Context, companyID, accountID, id uuid.UUID, in VacancyInput) (Vacancy, error) {
	normalizeVacancy(&in, today())
	if e := validateVacancy(in); !e.OK() {
		return Vacancy{}, &InputError{Fields: e}
	}
	var out Vacancy
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if _, err := getVacancyTx(ctx, tx, companyID, id); err != nil {
			return err
		}
		if err := validateVacancyRefs(ctx, tx, companyID, in); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE recruitment_vacancies SET title=$3, department_id=$4, position_id=$5,
			employment_status=$6, description=NULLIF($7,''), headcount=$8, status=$9, opened_at=$10::date,
			closed_at=NULLIF($11,'')::date, updated_at=now() WHERE company_id=$1 AND id=$2`,
			companyID, id, in.Title, in.DepartmentID, in.PositionID, in.EmploymentStatus, in.Description, in.Headcount,
			in.Status, in.OpenedAt, in.ClosedAt); err != nil {
			return err
		}
		var err error
		out, err = getVacancyTx(ctx, tx, companyID, id)
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "recruitment.vacancy.update", "recruitment_vacancy", id.String(),
			map[string]any{"title": out.Title, "status": out.Status})
	})
	return out, err
}

func (s *Service) DeleteVacancy(ctx context.Context, companyID, accountID, id uuid.UUID) error {
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		v, err := getVacancyTx(ctx, tx, companyID, id)
		if err != nil {
			return err
		}
		if v.ApplicantCount > 0 {
			return ErrInUse
		}
		if _, err := tx.Exec(ctx, `DELETE FROM recruitment_vacancies WHERE company_id=$1 AND id=$2`, companyID, id); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "recruitment.vacancy.delete", "recruitment_vacancy", id.String(),
			map[string]any{"title": v.Title})
	})
}

// ---- Pelamar ----

const applicantCols = `a.id, a.vacancy_id, COALESCE(v.title,''), a.name, COALESCE(a.email,''), COALESCE(a.phone,''),
	COALESCE(a.source,''), a.stage, to_char(a.applied_at,'YYYY-MM-DD'), COALESCE(a.note,''), a.employee_id,
	COALESCE(e.employee_no,''), a.created_at, a.updated_at`

const applicantFrom = ` FROM recruitment_applicants a
	LEFT JOIN recruitment_vacancies v ON v.company_id=a.company_id AND v.id=a.vacancy_id
	LEFT JOIN employees e ON e.company_id=a.company_id AND e.id=a.employee_id`

func scanApplicant(row pgx.Row) (Applicant, error) {
	var x Applicant
	err := row.Scan(&x.ID, &x.VacancyID, &x.VacancyTitle, &x.Name, &x.Email, &x.Phone, &x.Source, &x.Stage,
		&x.AppliedAt, &x.Note, &x.EmployeeID, &x.EmployeeNo, &x.CreatedAt, &x.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return x, ErrApplicantNotFound
	}
	return x, err
}

func getApplicantTx(ctx context.Context, tx pgx.Tx, companyID, id uuid.UUID) (Applicant, error) {
	return scanApplicant(tx.QueryRow(ctx, `SELECT `+applicantCols+applicantFrom+` WHERE a.company_id=$1 AND a.id=$2`, companyID, id))
}

func (s *Service) ListApplicants(ctx context.Context, companyID uuid.UUID, vacancyID *uuid.UUID, stage, search string) ([]Applicant, error) {
	out := []Applicant{}
	stage = strings.ToLower(strings.TrimSpace(stage))
	search = strings.TrimSpace(search)
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+applicantCols+applicantFrom+`
			WHERE a.company_id=$1 AND ($2::uuid IS NULL OR a.vacancy_id=$2) AND ($3='' OR a.stage=$3)
			AND ($4='' OR a.name ILIKE '%'||$4||'%' OR COALESCE(a.email,'') ILIKE '%'||$4||'%' OR COALESCE(a.phone,'') ILIKE '%'||$4||'%')
			ORDER BY a.applied_at DESC, a.created_at DESC LIMIT 500`, companyID, vacancyID, stage, search)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			x, err := scanApplicant(rows)
			if err != nil {
				return err
			}
			out = append(out, x)
		}
		return rows.Err()
	})
	return out, err
}

func vacancyForApplicant(ctx context.Context, tx pgx.Tx, companyID, vacancyID uuid.UUID, requireOpen bool) error {
	var status string
	if err := tx.QueryRow(ctx, `SELECT status FROM recruitment_vacancies WHERE company_id=$1 AND id=$2`, companyID, vacancyID).Scan(&status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if requireOpen && status != "open" {
		return ErrClosed
	}
	return nil
}

func (s *Service) CreateApplicant(ctx context.Context, companyID, accountID uuid.UUID, in ApplicantInput) (Applicant, error) {
	normalizeApplicant(&in, today())
	if e := validateApplicant(in); !e.OK() {
		return Applicant{}, &InputError{Fields: e}
	}
	var out Applicant
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if err := vacancyForApplicant(ctx, tx, companyID, *in.VacancyID, true); err != nil {
			return err
		}
		var id uuid.UUID
		err := tx.QueryRow(ctx, `INSERT INTO recruitment_applicants
			(company_id, vacancy_id, name, email, phone, source, stage, applied_at, note)
			VALUES ($1,$2,$3,NULLIF($4,''),NULLIF($5,''),NULLIF($6,''),$7,$8::date,NULLIF($9,'')) RETURNING id`,
			companyID, *in.VacancyID, in.Name, in.Email, in.Phone, in.Source, in.Stage, in.AppliedAt, in.Note).Scan(&id)
		if isUnique(err) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		out, err = getApplicantTx(ctx, tx, companyID, id)
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "recruitment.applicant.create", "recruitment_applicant", id.String(),
			map[string]any{"name": out.Name, "vacancy_id": out.VacancyID, "stage": out.Stage})
	})
	return out, err
}

func (s *Service) UpdateApplicant(ctx context.Context, companyID, accountID, id uuid.UUID, in ApplicantInput) (Applicant, error) {
	normalizeApplicant(&in, today())
	if in.VacancyID != nil && *in.VacancyID == uuid.Nil {
		in.VacancyID = nil
	}
	var out Applicant
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		cur, err := getApplicantTx(ctx, tx, companyID, id)
		if err != nil {
			return err
		}
		if cur.Stage == "hired" {
			return ErrHired
		}
		in.VacancyID = &cur.VacancyID
		if e := validateApplicant(in); !e.OK() {
			return &InputError{Fields: e}
		}
		if _, err := tx.Exec(ctx, `UPDATE recruitment_applicants SET name=$3, email=NULLIF($4,''), phone=NULLIF($5,''),
			source=NULLIF($6,''), stage=$7, applied_at=$8::date, note=NULLIF($9,''), updated_at=now()
			WHERE company_id=$1 AND id=$2`,
			companyID, id, in.Name, in.Email, in.Phone, in.Source, in.Stage, in.AppliedAt, in.Note); err != nil {
			if isUnique(err) {
				return ErrConflict
			}
			return err
		}
		out, err = getApplicantTx(ctx, tx, companyID, id)
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "recruitment.applicant.update", "recruitment_applicant", id.String(),
			map[string]any{"name": out.Name, "stage": out.Stage})
	})
	return out, err
}

func (s *Service) DeleteApplicant(ctx context.Context, companyID, accountID, id uuid.UUID) error {
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		cur, err := getApplicantTx(ctx, tx, companyID, id)
		if err != nil {
			return err
		}
		if cur.Stage == "hired" {
			return ErrHired
		}
		if _, err := tx.Exec(ctx, `DELETE FROM recruitment_applicants WHERE company_id=$1 AND id=$2`, companyID, id); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "recruitment.applicant.delete", "recruitment_applicant", id.String(),
			map[string]any{"name": cur.Name})
	})
}

// Hire membuat data karyawan dari pelamar (diterima) lalu menandai pelamar sebagai hired.
// Pembuatan karyawan memakai modul employee agar validasi, riwayat jabatan awal, dan log sama.
func (s *Service) Hire(ctx context.Context, companyID, accountID, id uuid.UUID, in HireInput) (Applicant, error) {
	in.EmployeeNo = strings.TrimSpace(in.EmployeeNo)
	in.JoinDate = strings.TrimSpace(in.JoinDate)
	in.EmploymentStatus = strings.ToLower(strings.TrimSpace(in.EmploymentStatus))
	if in.JoinDate == "" {
		in.JoinDate = today()
	}
	var name, email, phone, vacancyTitle, vacancyEmployment string
	var vacancyDept, vacancyPos *uuid.UUID
	var stage string
	var existingEmp *uuid.UUID
	var err error
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT a.name, COALESCE(a.email,''), COALESCE(a.phone,''), a.stage, a.employee_id,
			v.title, v.employment_status, v.department_id, v.position_id
			FROM recruitment_applicants a
			JOIN recruitment_vacancies v ON v.company_id=a.company_id AND v.id=a.vacancy_id
			WHERE a.company_id=$1 AND a.id=$2 FOR UPDATE OF a`, companyID, id).
			Scan(&name, &email, &phone, &stage, &existingEmp, &vacancyTitle, &vacancyEmployment, &vacancyDept, &vacancyPos)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrApplicantNotFound
		}
		return err
	})
	if err != nil {
		return Applicant{}, err
	}
	if stage == "hired" || existingEmp != nil {
		return Applicant{}, ErrHired
	}
	if in.EmploymentStatus == "" {
		in.EmploymentStatus = vacancyEmployment
	}
	deptID, posID := in.DepartmentID, in.PositionID
	if deptID == nil {
		deptID = vacancyDept
	}
	if posID == nil {
		posID = vacancyPos
	}
	emp, err := s.emp.Create(ctx, companyID, accountID, employee.EmployeeInput{
		EmployeeNo:       in.EmployeeNo,
		Name:             name,
		Email:            email,
		Phone:            phone,
		BranchID:         in.BranchID,
		DepartmentID:     deptID,
		PositionID:       posID,
		ShiftID:          in.ShiftID,
		SupervisorID:     in.SupervisorID,
		EmploymentStatus: in.EmploymentStatus,
		JoinDate:         in.JoinDate,
		Status:           "active",
	})
	if err != nil {
		var ie *employee.InputError
		if errors.As(err, &ie) {
			return Applicant{}, &InputError{Fields: ie.Fields}
		}
		if errors.Is(err, employee.ErrConflict) {
			return Applicant{}, ErrConflict
		}
		return Applicant{}, err
	}
	var out Applicant
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE recruitment_applicants SET stage='hired', employee_id=$3, updated_at=now()
			WHERE company_id=$1 AND id=$2`, companyID, id, emp.ID); err != nil {
			return err
		}
		var err error
		out, err = getApplicantTx(ctx, tx, companyID, id)
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "recruitment.applicant.hire", "recruitment_applicant", id.String(),
			map[string]any{"name": out.Name, "employee_id": emp.ID, "employee_no": emp.EmployeeNo, "vacancy": vacancyTitle})
	})
	if err != nil {
		return Applicant{}, fmt.Errorf("karyawan %s sudah dibuat, tetapi status pelamar gagal disimpan: %w", emp.EmployeeNo, err)
	}
	return out, nil
}
