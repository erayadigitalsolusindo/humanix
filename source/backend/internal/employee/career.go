package employee

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/validate"
)

// CareerRecord: satu baris riwayat jabatan (awal, promosi, mutasi, demosi, lainnya).
type CareerRecord struct {
	ID                 uuid.UUID  `json:"id"`
	EmployeeID         uuid.UUID  `json:"employee_id"`
	ChangeType         string     `json:"change_type"`
	EffectiveDate      string     `json:"effective_date"`
	FromBranchID       *uuid.UUID `json:"from_branch_id"`
	FromBranchName     string     `json:"from_branch_name"`
	FromDepartmentID   *uuid.UUID `json:"from_department_id"`
	FromDepartmentName string     `json:"from_department_name"`
	FromPositionID     *uuid.UUID `json:"from_position_id"`
	FromPositionName   string     `json:"from_position_name"`
	FromSupervisorID   *uuid.UUID `json:"from_supervisor_id"`
	FromSupervisorName string     `json:"from_supervisor_name"`
	ToBranchID         *uuid.UUID `json:"to_branch_id"`
	ToBranchName       string     `json:"to_branch_name"`
	ToDepartmentID     *uuid.UUID `json:"to_department_id"`
	ToDepartmentName   string     `json:"to_department_name"`
	ToPositionID       *uuid.UUID `json:"to_position_id"`
	ToPositionName     string     `json:"to_position_name"`
	ToSupervisorID     *uuid.UUID `json:"to_supervisor_id"`
	ToSupervisorName   string     `json:"to_supervisor_name"`
	Note               string     `json:"note"`
	CreatedAt          time.Time  `json:"created_at"`
}

// CareerInput: perubahan penempatan karyawan. Kolom yang kosong berarti tetap.
type CareerInput struct {
	ChangeType    string     `json:"change_type"`
	EffectiveDate string     `json:"effective_date"`
	BranchID      *uuid.UUID `json:"branch_id"`
	DepartmentID  *uuid.UUID `json:"department_id"`
	PositionID    *uuid.UUID `json:"position_id"`
	SupervisorID  *uuid.UUID `json:"supervisor_id"`
	Note          string     `json:"note"`
}

const careerCols = `h.id, h.employee_id, h.change_type, to_char(h.effective_date,'YYYY-MM-DD'),
	h.from_branch_id, COALESCE(fb.name,''), h.from_department_id, COALESCE(fd.name,''),
	h.from_position_id, COALESCE(fp.name,''), h.from_supervisor_id, COALESCE(fs.name,''),
	h.to_branch_id, COALESCE(tb.name,''), h.to_department_id, COALESCE(td.name,''),
	h.to_position_id, COALESCE(tp.name,''), h.to_supervisor_id, COALESCE(ts.name,''),
	COALESCE(h.note,''), h.created_at`

const careerFrom = ` FROM employee_career_history h
	LEFT JOIN branches fb ON fb.id=h.from_branch_id AND fb.company_id=h.company_id
	LEFT JOIN departments fd ON fd.id=h.from_department_id AND fd.company_id=h.company_id
	LEFT JOIN positions fp ON fp.id=h.from_position_id AND fp.company_id=h.company_id
	LEFT JOIN employees fs ON fs.id=h.from_supervisor_id AND fs.company_id=h.company_id
	LEFT JOIN branches tb ON tb.id=h.to_branch_id AND tb.company_id=h.company_id
	LEFT JOIN departments td ON td.id=h.to_department_id AND td.company_id=h.company_id
	LEFT JOIN positions tp ON tp.id=h.to_position_id AND tp.company_id=h.company_id
	LEFT JOIN employees ts ON ts.id=h.to_supervisor_id AND ts.company_id=h.company_id`

func scanCareer(row pgx.Row) (CareerRecord, error) {
	var c CareerRecord
	err := row.Scan(&c.ID, &c.EmployeeID, &c.ChangeType, &c.EffectiveDate,
		&c.FromBranchID, &c.FromBranchName, &c.FromDepartmentID, &c.FromDepartmentName,
		&c.FromPositionID, &c.FromPositionName, &c.FromSupervisorID, &c.FromSupervisorName,
		&c.ToBranchID, &c.ToBranchName, &c.ToDepartmentID, &c.ToDepartmentName,
		&c.ToPositionID, &c.ToPositionName, &c.ToSupervisorID, &c.ToSupervisorName,
		&c.Note, &c.CreatedAt)
	return c, err
}

func uuidPtrEq(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// insertInitialCareer mencatat penempatan awal karyawan baru (tipe initial).
func insertInitialCareer(ctx context.Context, tx pgx.Tx, companyID, accountID, employeeID uuid.UUID, joinDate string, branchID, departmentID, positionID, supervisorID *uuid.UUID) error {
	_, err := tx.Exec(ctx, `INSERT INTO employee_career_history
		(company_id, employee_id, change_type, effective_date, to_branch_id, to_department_id, to_position_id, to_supervisor_id, created_by)
		VALUES ($1,$2,'initial',$3::date,$4,$5,$6,$7,$8)`,
		companyID, employeeID, joinDate, branchID, departmentID, positionID, supervisorID, accountID)
	return err
}

// ListCareer: riwayat jabatan karyawan, urut tanggal efektif terbaru.
func (s *Service) ListCareer(ctx context.Context, companyID, employeeID uuid.UUID) ([]CareerRecord, error) {
	out := []CareerRecord{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM employees WHERE company_id=$1 AND id=$2)`, companyID, employeeID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
		rows, err := tx.Query(ctx, `SELECT `+careerCols+careerFrom+`
			WHERE h.company_id=$1 AND h.employee_id=$2
			ORDER BY h.effective_date DESC, h.created_at DESC, h.id DESC`, companyID, employeeID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			c, err := scanCareer(rows)
			if err != nil {
				return err
			}
			out = append(out, c)
		}
		return rows.Err()
	})
	return out, err
}

// CreateCareer mencatat mutasi/promosi/demosi lalu langsung memperbarui penempatan karyawan.
func (s *Service) CreateCareer(ctx context.Context, companyID, accountID, employeeID uuid.UUID, in CareerInput) (CareerRecord, error) {
	in.ChangeType = strings.ToLower(strings.TrimSpace(in.ChangeType))
	in.EffectiveDate = strings.TrimSpace(in.EffectiveDate)
	in.Note = strings.TrimSpace(in.Note)
	e := validate.Errors{}
	switch in.ChangeType {
	case "promotion", "mutation", "demotion", "other":
	default:
		e.Add("change_type", "pilih promotion|mutation|demotion|other")
	}
	if !validDate(in.EffectiveDate) {
		e.Add("effective_date", "format YYYY-MM-DD")
	} else if today := time.Now().In(time.FixedZone("WIB", 7*3600)).Format("2006-01-02"); in.EffectiveDate > today {
		e.Add("effective_date", "tidak boleh di masa depan")
	}
	validate.MaxLen(e, "note", in.Note, 500)
	if in.SupervisorID != nil && *in.SupervisorID == employeeID {
		e.Add("supervisor_id", "tidak boleh diri sendiri")
	}
	if !e.OK() {
		return CareerRecord{}, &InputError{Fields: e}
	}
	var out CareerRecord
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var status string
		var curBranch, curDept, curPos, curSup *uuid.UUID
		err := tx.QueryRow(ctx, `SELECT status, branch_id, department_id, position_id, supervisor_id
			FROM employees WHERE company_id=$1 AND id=$2 FOR UPDATE`, companyID, employeeID).
			Scan(&status, &curBranch, &curDept, &curPos, &curSup)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if status != "active" {
			return ErrInactive
		}
		toBranch, toDept, toPos, toSup := curBranch, curDept, curPos, curSup
		if in.BranchID != nil {
			toBranch = in.BranchID
		}
		if in.DepartmentID != nil {
			toDept = in.DepartmentID
		}
		if in.PositionID != nil {
			toPos = in.PositionID
		}
		if in.SupervisorID != nil {
			toSup = in.SupervisorID
		}
		if uuidPtrEq(toBranch, curBranch) && uuidPtrEq(toDept, curDept) && uuidPtrEq(toPos, curPos) && uuidPtrEq(toSup, curSup) {
			return &InputError{Fields: validate.Errors{"change_type": "tidak ada perubahan cabang, departemen, jabatan, atau atasan"}}
		}
		refs := []struct {
			sql   string
			id    *uuid.UUID
			field string
		}{
			{`SELECT EXISTS (SELECT 1 FROM branches WHERE company_id=$1 AND id=$2)`, toBranch, "branch_id"},
			{`SELECT EXISTS (SELECT 1 FROM departments WHERE company_id=$1 AND id=$2)`, toDept, "department_id"},
			{`SELECT EXISTS (SELECT 1 FROM positions WHERE company_id=$1 AND id=$2)`, toPos, "position_id"},
			{`SELECT EXISTS (SELECT 1 FROM employees WHERE company_id=$1 AND id=$2)`, toSup, "supervisor_id"},
		}
		for _, r := range refs {
			if r.id == nil {
				continue
			}
			var ok bool
			if err := tx.QueryRow(ctx, r.sql, companyID, *r.id).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return &InputError{Fields: validate.Errors{r.field: "tidak ditemukan di perusahaan ini"}}
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE employees SET branch_id=$3, department_id=$4, position_id=$5, supervisor_id=$6, updated_at=now()
			WHERE company_id=$1 AND id=$2`, companyID, employeeID, toBranch, toDept, toPos, toSup); err != nil {
			return err
		}
		var id uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO employee_career_history
			(company_id, employee_id, change_type, effective_date, from_branch_id, from_department_id, from_position_id, from_supervisor_id,
			 to_branch_id, to_department_id, to_position_id, to_supervisor_id, note, created_by)
			VALUES ($1,$2,$3,$4::date,$5,$6,$7,$8,$9,$10,$11,$12,NULLIF($13,''),$14) RETURNING id`,
			companyID, employeeID, in.ChangeType, in.EffectiveDate,
			curBranch, curDept, curPos, curSup, toBranch, toDept, toPos, toSup, in.Note, accountID).Scan(&id); err != nil {
			return err
		}
		out, err = scanCareer(tx.QueryRow(ctx, `SELECT `+careerCols+careerFrom+` WHERE h.company_id=$1 AND h.id=$2`, companyID, id))
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "employee.career.create", "employee", employeeID.String(),
			map[string]any{"change_type": out.ChangeType, "effective_date": out.EffectiveDate})
	})
	return out, err
}
