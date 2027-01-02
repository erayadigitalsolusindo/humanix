package employee

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/table"
	"eraya-hr/backend/internal/platform/validate"
)

type Service struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

func isUnique(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func validDate(s string) bool {
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

func validateEmployee(in *EmployeeInput) validate.Errors {
	in.EmployeeNo = strings.TrimSpace(in.EmployeeNo)
	in.Name = strings.TrimSpace(in.Name)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.NIK = strings.TrimSpace(in.NIK)
	in.BankName = strings.TrimSpace(in.BankName)
	in.BankAccountNo = strings.TrimSpace(in.BankAccountNo)
	in.BankAccountName = strings.TrimSpace(in.BankAccountName)
	e := validate.Errors{}
	validate.Required(e, "employee_no", in.EmployeeNo)
	validate.Required(e, "name", in.Name)
	validate.MaxLen(e, "employee_no", in.EmployeeNo, 40)
	validate.MaxLen(e, "name", in.Name, 150)
	validate.MaxLen(e, "nik", in.NIK, 32)
	validate.MaxLen(e, "bank_name", in.BankName, 80)
	validate.MaxLen(e, "bank_account_no", in.BankAccountNo, 40)
	validate.MaxLen(e, "bank_account_name", in.BankAccountName, 150)
	if in.Email != "" && !validate.Email(in.Email) {
		e.Add("email", "format email tidak valid")
	}
	if in.EmploymentStatus == "" {
		in.EmploymentStatus = "permanent"
	}
	switch in.EmploymentStatus {
	case "permanent", "contract", "intern", "daily":
	default:
		e.Add("employment_status", "nilai tidak dikenal")
	}
	if in.Status == "" {
		in.Status = "active"
	}
	switch in.Status {
	case "active", "inactive":
	default:
		e.Add("status", "nilai tidak dikenal")
	}
	if in.JoinDate == "" {
		in.JoinDate = time.Now().UTC().Format("2006-01-02")
	}
	if !validDate(in.JoinDate) {
		e.Add("join_date", "format YYYY-MM-DD")
	}
	if in.BirthDate != "" && !validDate(in.BirthDate) {
		e.Add("birth_date", "format YYYY-MM-DD")
	}
	if in.EndDate != "" && (!validDate(in.EndDate) || (validDate(in.JoinDate) && in.EndDate < in.JoinDate)) {
		e.Add("end_date", "format YYYY-MM-DD dan tidak boleh sebelum join_date")
	}
	if in.Gender != "" && in.Gender != "male" && in.Gender != "female" {
		e.Add("gender", "nilai tidak dikenal")
	}
	return e
}

const employeeCols = `id, employee_no, COALESCE(nik,''), name, COALESCE(email,''), COALESCE(phone,''), COALESCE(address,''),
	COALESCE(birth_place,''), to_char(birth_date,'YYYY-MM-DD'), COALESCE(gender,''), COALESCE(marital_status,''),
	COALESCE(ptkp_status,''), COALESCE(npwp,''), COALESCE(bpjs_kesehatan,''), COALESCE(bpjs_ketenagakerjaan,''),
	branch_id, department_id, position_id, shift_id, supervisor_id,
	employment_status, to_char(join_date,'YYYY-MM-DD'), to_char(end_date,'YYYY-MM-DD'), status, account_id, work_anywhere, device_bound_at,
	COALESCE(bank_name,''), COALESCE(bank_account_no,''), COALESCE(bank_account_name,''), tax_residency, pph26_rate::float8, pph21_dtp, created_at`

func scanEmployee(row pgx.Row) (Employee, error) {
	var x Employee
	var birthDate, endDate *string
	err := row.Scan(&x.ID, &x.EmployeeNo, &x.NIK, &x.Name, &x.Email, &x.Phone, &x.Address,
		&x.BirthPlace, &birthDate, &x.Gender, &x.MaritalStatus, &x.PTKPStatus, &x.NPWP, &x.BPJSKesehatan,
		&x.BPJSKetenagakerjaan, &x.BranchID, &x.DepartmentID, &x.PositionID, &x.ShiftID, &x.SupervisorID,
		&x.EmploymentStatus, &x.JoinDate, &endDate, &x.Status, &x.AccountID, &x.WorkAnywhere, &x.DeviceBoundAt,
		&x.BankName, &x.BankAccountNo, &x.BankAccountName, &x.TaxResidency, &x.PPh26Rate, &x.PPh21DTP, &x.CreatedAt)
	if err == nil {
		x.BirthDate = birthDate
		x.EndDate = endDate
	}
	return x, err
}

// validateRefs memastikan referensi organisasi (cabang, departemen, jabatan, shift, atasan, akun) milik perusahaan yang sama.
// FK PostgreSQL tidak melewati RLS, jadi referensi lintas tenant harus dicek di sini.
// Data organisasi nonaktif hanya diterima bila karyawan (employeeID; uuid.Nil = baru) memang sudah memakainya.
func validateRefs(ctx context.Context, tx pgx.Tx, companyID, employeeID uuid.UUID, in EmployeeInput) error {
	checks := []struct {
		sql   string
		id    *uuid.UUID
		field string
	}{
		{refSQL("branches", "branch_id"), in.BranchID, "branch_id"},
		{refSQL("departments", "department_id"), in.DepartmentID, "department_id"},
		{refSQL("positions", "position_id"), in.PositionID, "position_id"},
		{refSQL("shifts", "shift_id"), in.ShiftID, "shift_id"},
		{`SELECT EXISTS (SELECT 1 FROM employees WHERE company_id=$1 AND id=$2 AND id<>$3)`, in.SupervisorID, "supervisor_id"},
	}
	for _, c := range checks {
		if c.id == nil {
			continue
		}
		var ok bool
		if err := tx.QueryRow(ctx, c.sql, companyID, *c.id, employeeID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return &InputError{Fields: validate.Errors{c.field: "tidak ditemukan atau nonaktif di perusahaan ini"}}
		}
	}
	return nil
}

func refSQL(table, column string) string {
	return `SELECT EXISTS (SELECT 1 FROM ` + table + ` x WHERE x.company_id=$1 AND x.id=$2 AND (x.is_active
		OR EXISTS (SELECT 1 FROM employees e WHERE e.company_id=$1 AND e.id=$3 AND e.` + column + `=x.id)))`
}

func (s *Service) Create(ctx context.Context, companyID, accountID uuid.UUID, in EmployeeInput) (Employee, error) {
	if e := validateEmployee(&in); !e.OK() {
		return Employee{}, &InputError{Fields: e}
	}
	var emp Employee
	var err error
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if err := validateRefs(ctx, tx, companyID, uuid.Nil, in); err != nil {
			return err
		}
		row := tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, nik, name, email, phone, address, birth_place, birth_date, gender, marital_status, ptkp_status, npwp, bpjs_kesehatan, bpjs_ketenagakerjaan, branch_id, department_id, position_id, shift_id, supervisor_id, employment_status, join_date, end_date, status, bank_name, bank_account_no, bank_account_name)
			VALUES ($1,$2,NULLIF($3,''),$4,NULLIF($5,''),NULLIF($6,''),NULLIF($7,''),NULLIF($8,''),NULLIF($9,'')::date,NULLIF($10,''),NULLIF($11,''),NULLIF($12,''),NULLIF($13,''),NULLIF($14,''),NULLIF($15,''),$16,$17,$18,$19,$20,$21,$22::date,NULLIF($23,'')::date,$24,NULLIF($25,''),NULLIF($26,''),NULLIF($27,''))
			RETURNING `+employeeCols,
			companyID, in.EmployeeNo, in.NIK, in.Name, in.Email, in.Phone, in.Address, in.BirthPlace, in.BirthDate, in.Gender, in.MaritalStatus, in.PTKPStatus, in.NPWP, in.BPJSKesehatan, in.BPJSKetenagakerjaan,
			in.BranchID, in.DepartmentID, in.PositionID, in.ShiftID, in.SupervisorID, in.EmploymentStatus, in.JoinDate, in.EndDate, in.Status,
			in.BankName, in.BankAccountNo, in.BankAccountName)
		emp, err = scanEmployee(row)
		if err != nil {
			return err
		}
		if err := insertInitialCareer(ctx, tx, companyID, accountID, emp.ID, emp.JoinDate, emp.BranchID, emp.DepartmentID, emp.PositionID, emp.SupervisorID); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "employee.create", "employee", emp.ID.String(), map[string]any{"employee_no": emp.EmployeeNo})
	})
	if isUnique(err) {
		return Employee{}, ErrConflict
	}
	return emp, err
}

func (s *Service) Get(ctx context.Context, companyID, id uuid.UUID) (Employee, error) {
	var emp Employee
	var birthDate, endDate *string
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var err error
		emp, err = scanEmployee(tx.QueryRow(ctx, `SELECT `+employeeCols+` FROM employees WHERE company_id = $1 AND id = $2`, companyID, id))
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT
			COALESCE((SELECT name FROM departments WHERE id = $1),''),
			COALESCE((SELECT name FROM positions WHERE id = $2),''),
			COALESCE((SELECT name FROM branches WHERE id = $3),''),
			COALESCE((SELECT name FROM shifts WHERE id = $4),'')`,
			emp.DepartmentID, emp.PositionID, emp.BranchID, emp.ShiftID).Scan(&emp.DepartmentName, &emp.PositionName, &emp.BranchName, &emp.ShiftName); err != nil {
			return err
		}
		_ = birthDate
		_ = endDate
		return nil
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Employee{}, ErrNotFound
	}
	return emp, err
}

func (s *Service) List(ctx context.Context, companyID uuid.UUID, f ListFilter) (ListResult, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.Limit < 1 || f.Limit > 200 {
		f.Limit = 50
	}
	res := ListResult{Items: []Employee{}, Page: f.Page, Limit: f.Limit}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		where := `company_id = $1`
		args := []any{companyID}
		if f.Status != "" {
			args = append(args, f.Status)
			where += fmt.Sprintf(" AND status = $%d", len(args))
		}
		if f.DepartmentID != nil {
			args = append(args, *f.DepartmentID)
			where += fmt.Sprintf(" AND department_id = $%d", len(args))
		}
		if strings.TrimSpace(f.Search) != "" {
			args = append(args, "%"+strings.TrimSpace(f.Search)+"%")
			where += fmt.Sprintf(" AND (name ILIKE $%d OR employee_no ILIKE $%d OR COALESCE(email,'') ILIKE $%d OR COALESCE(nik,'') ILIKE $%d)", len(args), len(args), len(args), len(args))
		}
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM employees WHERE `+where, args...).Scan(&res.Total); err != nil {
			return err
		}
		args = append(args, f.Limit, (f.Page-1)*f.Limit)
		rows, err := tx.Query(ctx, `SELECT `+employeeCols+` FROM employees WHERE `+where+` ORDER BY name LIMIT $`+fmt.Sprint(len(args)-1)+` OFFSET $`+fmt.Sprint(len(args)), args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			emp, err := scanEmployee(rows)
			if err != nil {
				return err
			}
			res.Items = append(res.Items, emp)
		}
		return rows.Err()
	})
	return res, err
}

func (s *Service) Update(ctx context.Context, companyID, accountID, id uuid.UUID, in EmployeeInput) (Employee, error) {
	if e := validateEmployee(&in); !e.OK() {
		return Employee{}, &InputError{Fields: e}
	}
	var emp Employee
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if in.SupervisorID != nil && *in.SupervisorID == id {
			return &InputError{Fields: validate.Errors{"supervisor_id": "tidak boleh diri sendiri"}}
		}
		if err := validateRefs(ctx, tx, companyID, id, in); err != nil {
			return err
		}
		var before string
		if err := tx.QueryRow(ctx, `SELECT status FROM employees WHERE company_id=$1 AND id=$2 FOR UPDATE`, companyID, id).Scan(&before); err != nil {
			return err
		}
		row := tx.QueryRow(ctx, `UPDATE employees SET employee_no=$3, nik=NULLIF($4,''), name=$5, email=NULLIF($6,''), phone=NULLIF($7,''), address=NULLIF($8,''), birth_place=NULLIF($9,''), birth_date=NULLIF($10,'')::date, gender=NULLIF($11,''), marital_status=NULLIF($12,''), ptkp_status=NULLIF($13,''), npwp=NULLIF($14,''), bpjs_kesehatan=NULLIF($15,''), bpjs_ketenagakerjaan=NULLIF($16,''), branch_id=$17, department_id=$18, position_id=$19, shift_id=$20, supervisor_id=$21, employment_status=$22, join_date=$23::date, end_date=NULLIF($24,'')::date, status=$25, bank_name=NULLIF($26,''), bank_account_no=NULLIF($27,''), bank_account_name=NULLIF($28,''), updated_at=now()
			WHERE company_id=$1 AND id=$2 RETURNING `+employeeCols,
			companyID, id, in.EmployeeNo, in.NIK, in.Name, in.Email, in.Phone, in.Address, in.BirthPlace, in.BirthDate, in.Gender, in.MaritalStatus, in.PTKPStatus, in.NPWP, in.BPJSKesehatan, in.BPJSKetenagakerjaan,
			in.BranchID, in.DepartmentID, in.PositionID, in.ShiftID, in.SupervisorID, in.EmploymentStatus, in.JoinDate, in.EndDate, in.Status,
			in.BankName, in.BankAccountNo, in.BankAccountName)
		var err error
		emp, err = scanEmployee(row)
		if err != nil {
			return err
		}
		if err := revokeIAS(ctx, tx, companyID, accountID, id); err != nil {
			return err
		}
		if before != emp.Status {
			if err := setAccess(ctx, tx, companyID, id, emp.Status == "active"); err != nil {
				return err
			}
		}
		return activity.Log(ctx, tx, companyID, &accountID, "employee.update", "employee", emp.ID.String(), map[string]any{"employee_no": emp.EmployeeNo})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Employee{}, ErrNotFound
	}
	if isUnique(err) {
		return Employee{}, ErrConflict
	}
	return emp, err
}

// SetBank mengubah rekening bank karyawan saja (tanpa mengubah data kepegawaian lain).
func (s *Service) SetBank(ctx context.Context, companyID, accountID, id uuid.UUID, in BankInput) (Employee, error) {
	in.BankName = strings.TrimSpace(in.BankName)
	in.BankAccountNo = strings.TrimSpace(in.BankAccountNo)
	in.BankAccountName = strings.TrimSpace(in.BankAccountName)
	e := validate.Errors{}
	validate.MaxLen(e, "bank_name", in.BankName, 80)
	validate.MaxLen(e, "bank_account_no", in.BankAccountNo, 40)
	validate.MaxLen(e, "bank_account_name", in.BankAccountName, 150)
	if !e.OK() {
		return Employee{}, &InputError{Fields: e}
	}
	var emp Employee
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var err error
		emp, err = scanEmployee(tx.QueryRow(ctx, `UPDATE employees SET bank_name=NULLIF($3,''), bank_account_no=NULLIF($4,''), bank_account_name=NULLIF($5,''), updated_at=now()
			WHERE company_id=$1 AND id=$2 RETURNING `+employeeCols,
			companyID, id, in.BankName, in.BankAccountNo, in.BankAccountName))
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "employee.bank.set", "employee", id.String(), map[string]any{"bank_name": in.BankName})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Employee{}, ErrNotFound
	}
	return emp, err
}

// SetTax mengubah status pajak karyawan (HR-PR-05): residen/non-residen (PPh 26 + tarif P3B) dan PPh 21 DTP.
func (s *Service) SetTax(ctx context.Context, companyID, accountID, id uuid.UUID, in TaxInput) (Employee, error) {
	e := validate.Errors{}
	if in.TaxResidency != "resident" && in.TaxResidency != "non_resident" {
		e.Add("tax_residency", "pilih resident atau non_resident")
	}
	if in.PPh26Rate < 0 || in.PPh26Rate > 20 {
		e.Add("pph26_rate", "antara 0 dan 20 persen")
	}
	if in.PPh21DTP && in.TaxResidency == "non_resident" {
		e.Add("pph21_dtp", "DTP hanya untuk PPh 21 karyawan residen")
	}
	if !e.OK() {
		return Employee{}, &InputError{Fields: e}
	}
	var emp Employee
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var err error
		emp, err = scanEmployee(tx.QueryRow(ctx, `UPDATE employees SET tax_residency=$3, pph26_rate=$4, pph21_dtp=$5, updated_at=now()
			WHERE company_id=$1 AND id=$2 RETURNING `+employeeCols, companyID, id, in.TaxResidency, in.PPh26Rate, in.PPh21DTP))
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "employee.tax.set", "employee", id.String(), in)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Employee{}, ErrNotFound
	}
	return emp, err
}

// revokeIAS mencabut akses IAS akun milik karyawan yang nonaktif (tertaut, atau beremail sama bila belum pernah tertaut).
// Pengiriman ke IAS dilakukan setelah commit.
func revokeIAS(ctx context.Context, tx pgx.Tx, companyID, actorID, id uuid.UUID) error {
	var accountID uuid.UUID
	err := tx.QueryRow(ctx, `UPDATE company_members cm SET apps = array_remove(cm.apps, 'ias'), ias_role = NULL, ias_sync_pending = true, ias_sync_error = NULL
		FROM employees e JOIN accounts a ON a.id = e.account_id OR (e.account_id IS NULL AND lower(a.email) = lower(e.email))
		WHERE e.company_id = $1 AND e.id = $2 AND e.status = 'inactive' AND cm.company_id = $1 AND cm.account_id = a.id AND 'ias' = ANY(cm.apps)
		RETURNING cm.account_id`, companyID, id).Scan(&accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return activity.Log(ctx, tx, companyID, &actorID, "member.apps", "account", accountID.String(), map[string]any{"revoked": "ias", "reason": "karyawan nonaktif"})
}

// setAccess memberi atau mencabut akses HR akun karyawan (dikenali seperti di revokeIAS) saat statusnya berganti. Tanpa akses itu token yang masih berlaku dan login baru di
// perusahaan ini ditolak. Pemilik tidak bisa terkunci.
func setAccess(ctx context.Context, tx pgx.Tx, companyID, id uuid.UUID, on bool) error {
	_, err := tx.Exec(ctx, `UPDATE company_members cm SET apps = CASE WHEN $3 THEN array_append(array_remove(cm.apps, 'hr'), 'hr') ELSE array_remove(cm.apps, 'hr') END
		FROM employees e JOIN accounts a ON e.account_id = a.id OR (e.account_id IS NULL AND lower(a.email) = lower(e.email)), roles r
		WHERE e.company_id = $1 AND e.id = $2 AND cm.company_id = $1 AND cm.account_id = a.id AND r.id = cm.role_id AND r.name <> 'owner'`, companyID, id, on)
	return err
}

func (s *Service) Deactivate(ctx context.Context, companyID, accountID, id uuid.UUID) error {
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error { return deactivate(ctx, tx, companyID, accountID, id) })
}

func deactivate(ctx context.Context, tx pgx.Tx, companyID, accountID, id uuid.UUID) error {
	tag, err := tx.Exec(ctx, `UPDATE employees SET status='inactive', device_id=NULL, device_bound_at=NULL, updated_at=now() WHERE company_id=$1 AND id=$2`, companyID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if err := revokeIAS(ctx, tx, companyID, accountID, id); err != nil {
		return err
	}
	if err := setAccess(ctx, tx, companyID, id, false); err != nil {
		return err
	}
	return activity.Log(ctx, tx, companyID, &accountID, "employee.deactivate", "employee", id.String(), map[string]any{})
}

// ---- Kontrak ----

func (s *Service) ListContracts(ctx context.Context, companyID, employeeID uuid.UUID) ([]Contract, error) {
	out := []Contract{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM employees WHERE company_id=$1 AND id=$2)`, companyID, employeeID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
		rows, err := tx.Query(ctx, `SELECT id, employee_id, contract_no, contract_type, to_char(start_date,'YYYY-MM-DD'), to_char(end_date,'YYYY-MM-DD'), COALESCE(notes,''), attachment IS NOT NULL, created_at FROM employee_contracts WHERE company_id=$1 AND employee_id=$2 ORDER BY start_date DESC`, companyID, employeeID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var c Contract
			var end *string
			if err := rows.Scan(&c.ID, &c.EmployeeID, &c.ContractNo, &c.ContractType, &c.StartDate, &end, &c.Notes, &c.HasAttachment, &c.CreatedAt); err != nil {
				return err
			}
			c.EndDate = end
			out = append(out, c)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) CreateContract(ctx context.Context, companyID, accountID, employeeID uuid.UUID, in ContractInput) (Contract, error) {
	in.ContractNo = strings.TrimSpace(in.ContractNo)
	in.ContractType = strings.TrimSpace(in.ContractType)
	e := validate.Errors{}
	validate.Required(e, "contract_no", in.ContractNo)
	validate.MaxLen(e, "contract_no", in.ContractNo, 80)
	if in.ContractType == "" {
		in.ContractType = "pkwt"
	}
	switch in.ContractType {
	case "pkwtt", "pkwt", "internship", "other":
	default:
		e.Add("contract_type", "nilai tidak dikenal")
	}
	if !validDate(in.StartDate) {
		e.Add("start_date", "format YYYY-MM-DD")
	}
	if in.EndDate != "" && (!validDate(in.EndDate) || in.EndDate < in.StartDate) {
		e.Add("end_date", "format YYYY-MM-DD dan tidak boleh sebelum start_date")
	}
	validateContractPDF(e, in.Attachment)
	if !e.OK() {
		return Contract{}, &InputError{Fields: e}
	}
	var c Contract
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM employees WHERE company_id=$1 AND id=$2)`, companyID, employeeID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
		var end *string
		err := tx.QueryRow(ctx, `INSERT INTO employee_contracts (company_id, employee_id, contract_no, contract_type, start_date, end_date, notes, attachment)
			VALUES ($1,$2,$3,$4,$5::date,NULLIF($6,'')::date,NULLIF($7,''),NULLIF($8,''))
			RETURNING id, employee_id, contract_no, contract_type, to_char(start_date,'YYYY-MM-DD'), to_char(end_date,'YYYY-MM-DD'), COALESCE(notes,''), attachment IS NOT NULL, created_at`,
			companyID, employeeID, in.ContractNo, in.ContractType, in.StartDate, in.EndDate, in.Notes, in.Attachment).
			Scan(&c.ID, &c.EmployeeID, &c.ContractNo, &c.ContractType, &c.StartDate, &end, &c.Notes, &c.HasAttachment, &c.CreatedAt)
		if err != nil {
			return err
		}
		c.EndDate = end
		return activity.Log(ctx, tx, companyID, &accountID, "employee.contract.create", "employee_contract", c.ID.String(), map[string]any{"employee_id": employeeID, "contract_no": c.ContractNo})
	})
	if isUnique(err) {
		return Contract{}, ErrConflict
	}
	return c, err
}

// ---- Impor CSV ----

var csvHeaderAlias = map[string]string{
	"employee_no": "employee_no", "nik": "nik", "name": "name", "email": "email", "phone": "phone",
	"address": "address", "birth_place": "birth_place", "birth_date": "birth_date", "gender": "gender",
	"marital_status": "marital_status", "ptkp_status": "ptkp_status", "npwp": "npwp",
	"bpjs_kesehatan": "bpjs_kesehatan", "bpjs_ketenagakerjaan": "bpjs_ketenagakerjaan",
	"department_code": "department_code", "position_code": "position_code", "branch_code": "branch_code",
	"shift_name": "shift_name", "employment_status": "employment_status", "join_date": "join_date",
}

// ExportColumns: urutan kolom ekspor; kolom yang dikenal impor bisa diimpor ulang (kolom lain diabaikan impor).
var ExportColumns = []string{"employee_no", "nik", "name", "email", "phone", "address", "birth_place", "birth_date", "gender",
	"marital_status", "ptkp_status", "npwp", "bpjs_kesehatan", "bpjs_ketenagakerjaan", "branch_code", "department_code",
	"position_code", "shift_name", "employment_status", "join_date", "end_date", "status", "bank_name", "bank_account_no", "bank_account_name"}

// ExportRows mengembalikan baris ekspor karyawan (status kosong = semua) sesuai ExportColumns.
func (s *Service) ExportRows(ctx context.Context, companyID uuid.UUID, status string) ([][]string, error) {
	out := [][]string{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT e.employee_no, COALESCE(e.nik,''), e.name, COALESCE(e.email,''), COALESCE(e.phone,''), COALESCE(e.address,''),
				COALESCE(e.birth_place,''), COALESCE(to_char(e.birth_date,'YYYY-MM-DD'),''), COALESCE(e.gender,''), COALESCE(e.marital_status,''),
				COALESCE(e.ptkp_status,''), COALESCE(e.npwp,''), COALESCE(e.bpjs_kesehatan,''), COALESCE(e.bpjs_ketenagakerjaan,''),
				COALESCE(b.code,''), COALESCE(d.code,''), COALESCE(p.code,''), COALESCE(sh.name,''), e.employment_status,
				COALESCE(to_char(e.join_date,'YYYY-MM-DD'),''), COALESCE(to_char(e.end_date,'YYYY-MM-DD'),''), e.status,
				COALESCE(e.bank_name,''), COALESCE(e.bank_account_no,''), COALESCE(e.bank_account_name,'')
			FROM employees e
			LEFT JOIN branches b ON b.id=e.branch_id LEFT JOIN departments d ON d.id=e.department_id
			LEFT JOIN positions p ON p.id=e.position_id LEFT JOIN shifts sh ON sh.id=e.shift_id
			WHERE e.company_id=$1 AND ($2 = '' OR e.status=$2) ORDER BY e.employee_no`, companyID, status)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			rec := make([]string, len(ExportColumns))
			dst := make([]any, len(rec))
			for i := range rec {
				dst[i] = &rec[i]
			}
			if err := rows.Scan(dst...); err != nil {
				return err
			}
			out = append(out, rec)
		}
		return rows.Err()
	})
	return out, err
}

// ImportCSV memvalidasi (dan bila dryRun=false tanpa galat, menyimpan) data karyawan dari CSV.
func (s *Service) ImportCSV(ctx context.Context, companyID, accountID uuid.UUID, csvText string, dryRun bool) (ImportReport, error) {
	rep := ImportReport{Errors: []RowError{}}
	r := csv.NewReader(strings.NewReader(strings.TrimPrefix(csvText, "\ufeff")))
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true
	records, err := r.ReadAll()
	if err != nil {
		return rep, &InputError{Fields: validate.Errors{"csv": "CSV tidak dapat dibaca: " + err.Error()}}
	}
	return s.importRecords(ctx, companyID, accountID, records, dryRun)
}

// ImportXLSX sama dengan ImportCSV tetapi membaca lembar pertama berkas Excel (HR-EMP-11).
func (s *Service) ImportXLSX(ctx context.Context, companyID, accountID uuid.UUID, data []byte, dryRun bool) (ImportReport, error) {
	records, err := table.ReadXLSX(data)
	if err != nil {
		return ImportReport{Errors: []RowError{}}, &InputError{Fields: validate.Errors{"xlsx": "berkas Excel tidak dapat dibaca"}}
	}
	return s.importRecords(ctx, companyID, accountID, records, dryRun)
}

// importRecords: baris pertama = header (nama kolom seperti csvHeaderAlias), baris galat dilaporkan per nomor baris.
func (s *Service) importRecords(ctx context.Context, companyID, accountID uuid.UUID, records [][]string, dryRun bool) (ImportReport, error) {
	rep := ImportReport{Errors: []RowError{}}
	var err error
	if len(records) < 2 {
		return rep, &InputError{Fields: validate.Errors{"csv": "CSV minimal berisi header dan satu baris data"}}
	}
	idx := map[string]int{}
	for i, h := range records[0] {
		key := strings.ToLower(strings.TrimSpace(h))
		if canon, ok := csvHeaderAlias[key]; ok {
			idx[canon] = i
		}
	}
	for _, req := range []string{"employee_no", "name"} {
		if _, ok := idx[req]; !ok {
			return rep, &InputError{Fields: validate.Errors{"csv": "kolom wajib tidak ada: " + req}}
		}
	}
	if _, ok := idx["department_code"]; ok {
		_ = ok
	}

	type rowData struct {
		in         EmployeeInput
		department string
		position   string
		branch     string
		shift      string
		line       int
	}
	rows := make([]rowData, 0, len(records)-1)
	get := func(rec []string, col string) string {
		i, ok := idx[col]
		if !ok || i >= len(rec) {
			return ""
		}
		return strings.TrimSpace(rec[i])
	}
	for n, rec := range records[1:] {
		lineNo := n + 2
		if strings.TrimSpace(strings.Join(rec, "")) == "" {
			continue // baris kosong (CSV maupun Excel)
		}
		rep.Total++
		in := EmployeeInput{
			EmployeeNo: get(rec, "employee_no"), NIK: get(rec, "nik"), Name: get(rec, "name"),
			Email: get(rec, "email"), Phone: get(rec, "phone"), Address: get(rec, "address"),
			BirthPlace: get(rec, "birth_place"), BirthDate: get(rec, "birth_date"), Gender: get(rec, "gender"),
			MaritalStatus: get(rec, "marital_status"), PTKPStatus: get(rec, "ptkp_status"), NPWP: get(rec, "npwp"),
			BPJSKesehatan: get(rec, "bpjs_kesehatan"), BPJSKetenagakerjaan: get(rec, "bpjs_ketenagakerjaan"),
			EmploymentStatus: get(rec, "employment_status"), JoinDate: get(rec, "join_date"),
		}
		e := validateEmployee(&in)
		if len(e) > 0 {
			fields := make([]string, 0, len(e))
			for k := range e {
				fields = append(fields, k)
			}
			sortStrings(fields)
			rep.Errors = append(rep.Errors, RowError{Row: lineNo, Fields: fields})
			continue
		}
		rows = append(rows, rowData{in: in, department: get(rec, "department_code"), position: get(rec, "position_code"), branch: get(rec, "branch_code"), shift: get(rec, "shift_name"), line: lineNo})
	}

	// Cek duplikat (di dalam CSV dan terhadap database) juga saat pratinjau.
	if len(rows) > 0 {
		existingNo, existingNik, existingEmail := map[string]bool{}, map[string]bool{}, map[string]bool{}
		err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
			dbRows, err := tx.Query(ctx, `SELECT lower(employee_no), COALESCE(lower(nik),''), COALESCE(lower(email),'') FROM employees WHERE company_id=$1`, companyID)
			if err != nil {
				return err
			}
			defer dbRows.Close()
			for dbRows.Next() {
				var no, nik, email string
				if err := dbRows.Scan(&no, &nik, &email); err != nil {
					return err
				}
				existingNo[no] = true
				if nik != "" {
					existingNik[nik] = true
				}
				if email != "" {
					existingEmail[email] = true
				}
			}
			return dbRows.Err()
		})
		if err != nil {
			return rep, err
		}
		seenNo, seenNik, seenEmail := map[string]bool{}, map[string]bool{}, map[string]bool{}
		clean := rows[:0]
		for _, rd := range rows {
			no, nik, email := strings.ToLower(rd.in.EmployeeNo), strings.ToLower(rd.in.NIK), strings.ToLower(rd.in.Email)
			var fields []string
			if existingNo[no] || seenNo[no] {
				fields = append(fields, "employee_no")
			}
			if nik != "" && (existingNik[nik] || seenNik[nik]) {
				fields = append(fields, "nik")
			}
			if email != "" && (existingEmail[email] || seenEmail[email]) {
				fields = append(fields, "email")
			}
			seenNo[no] = true
			if nik != "" {
				seenNik[nik] = true
			}
			if email != "" {
				seenEmail[email] = true
			}
			if len(fields) > 0 {
				rep.Errors = append(rep.Errors, RowError{Row: rd.line, Fields: fields})
				continue
			}
			clean = append(clean, rd)
		}
		rows = clean
	}
	for i := 0; i < len(rep.Errors); i++ {
		for j := i + 1; j < len(rep.Errors); j++ {
			if rep.Errors[j].Row < rep.Errors[i].Row {
				rep.Errors[i], rep.Errors[j] = rep.Errors[j], rep.Errors[i]
			}
		}
	}
	if dryRun || len(rep.Errors) > 0 {
		rep.Valid = len(rows)
		return rep, nil
	}
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		// Lookup kode → id sekali per impor.
		lookup := func(sql, val string) *uuid.UUID {
			if val == "" {
				return nil
			}
			var id uuid.UUID
			if err := tx.QueryRow(ctx, sql, companyID, val).Scan(&id); err != nil {
				return nil
			}
			return &id
		}
		var imported int
		for _, rd := range rows {
			in := rd.in
			in.DepartmentID = lookup(`SELECT id FROM departments WHERE company_id=$1 AND lower(code)=lower($2) AND is_active`, rd.department)
			in.PositionID = lookup(`SELECT id FROM positions WHERE company_id=$1 AND lower(code)=lower($2) AND is_active`, rd.position)
			in.BranchID = lookup(`SELECT id FROM branches WHERE company_id=$1 AND lower(code)=lower($2) AND is_active`, rd.branch)
			in.ShiftID = lookup(`SELECT id FROM shifts WHERE company_id=$1 AND lower(name)=lower($2) AND is_active`, rd.shift)
			empID, err := insertEmployee(ctx, tx, companyID, in)
			if err != nil {
				return fmt.Errorf("baris %d: %w", rd.line, err)
			}
			if err := insertInitialCareer(ctx, tx, companyID, accountID, empID, in.JoinDate, in.BranchID, in.DepartmentID, in.PositionID, in.SupervisorID); err != nil {
				return fmt.Errorf("baris %d: %w", rd.line, err)
			}
			imported++
		}
		rep.Imported = imported
		return activity.Log(ctx, tx, companyID, &accountID, "employee.import", "employee", "", map[string]any{"imported": imported})
	})
	if isUnique(err) {
		return rep, ErrConflict
	}
	rep.Valid = len(rows)
	return rep, err
}

func insertEmployee(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, in EmployeeInput) (uuid.UUID, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, nik, name, email, phone, address, birth_place, birth_date, gender, marital_status, ptkp_status, npwp, bpjs_kesehatan, bpjs_ketenagakerjaan, branch_id, department_id, position_id, shift_id, supervisor_id, employment_status, join_date, end_date, status)
		VALUES ($1,$2,NULLIF($3,''),$4,NULLIF($5,''),NULLIF($6,''),NULLIF($7,''),NULLIF($8,''),NULLIF($9,'')::date,NULLIF($10,''),NULLIF($11,''),NULLIF($12,''),NULLIF($13,''),NULLIF($14,''),NULLIF($15,''),$16,$17,$18,$19,$20,$21,$22::date,NULLIF($23,'')::date,$24)
		RETURNING id`,
		companyID, in.EmployeeNo, in.NIK, in.Name, in.Email, in.Phone, in.Address, in.BirthPlace, in.BirthDate, in.Gender, in.MaritalStatus, in.PTKPStatus, in.NPWP, in.BPJSKesehatan, in.BPJSKetenagakerjaan,
		in.BranchID, in.DepartmentID, in.PositionID, in.ShiftID, in.SupervisorID, in.EmploymentStatus, in.JoinDate, in.EndDate, in.Status).Scan(&id)
	return id, err
}

var _ = regexp.MustCompile

func sortStrings(s []string) {
	for i := 0; i < len(s); i++ {
		for j := i + 1; j < len(s); j++ {
			if s[j] < s[i] {
				s[i], s[j] = s[j], s[i]
			}
		}
	}
}

// ResolveForAccount menautkan akun login ke karyawan (lewat account_id atau email yang sama).
func (s *Service) ResolveForAccount(ctx context.Context, companyID, accountID uuid.UUID) (EmployeeRef, error) {
	var ref EmployeeRef
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var linked bool
		err := tx.QueryRow(ctx, `SELECT e.id, e.name, COALESCE(e.email,''), e.department_id, e.shift_id, e.account_id IS NOT NULL, `+workAnywhereExpr+`
			FROM employees e WHERE e.company_id=$1 AND e.account_id=$2 AND e.status='active' LIMIT 1`, companyID, accountID).
			Scan(&ref.ID, &ref.Name, &ref.Email, &ref.DepartmentID, &ref.ShiftID, &linked, &ref.WorkAnywhere)
		if errors.Is(err, pgx.ErrNoRows) {
			err = tx.QueryRow(ctx, `SELECT e.id, e.name, COALESCE(e.email,''), e.department_id, e.shift_id, e.account_id IS NOT NULL, `+workAnywhereExpr+`
				FROM employees e JOIN accounts a ON a.id = $2 AND lower(a.email) = lower(COALESCE(e.email,''))
				WHERE e.company_id=$1 AND e.status='active' LIMIT 1`, companyID, accountID).
				Scan(&ref.ID, &ref.Name, &ref.Email, &ref.DepartmentID, &ref.ShiftID, &linked, &ref.WorkAnywhere)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotLinked
			}
			if err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
		if !linked {
			if _, err := tx.Exec(ctx, `UPDATE employees SET account_id=$1, updated_at=now() WHERE company_id=$2 AND id=$3`, accountID, companyID, ref.ID); err != nil {
				return err
			}
		}
		return nil
	})
	return ref, err
}

// LoginEmail mengembalikan email login untuk nomor induk karyawan aktif: email akun tertaut,
// atau email karyawan bila belum tertaut. ErrNotFound bila tidak ada.
func (s *Service) LoginEmail(ctx context.Context, companyID uuid.UUID, employeeNo string) (string, error) {
	var email string
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT COALESCE((SELECT a.email FROM accounts a WHERE a.id = e.account_id), e.email, '')
			FROM employees e WHERE e.company_id=$1 AND lower(e.employee_no)=lower($2) AND e.status='active'`,
			companyID, strings.TrimSpace(employeeNo)).Scan(&email)
	})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && email == "") {
		return "", ErrNotFound
	}
	return email, err
}

// workAnywhereExpr: izin WFH dari karyawan sendiri atau departemennya (alias tabel karyawan = e).
const workAnywhereExpr = `(e.work_anywhere OR COALESCE((SELECT d.work_anywhere FROM departments d WHERE d.company_id = e.company_id AND d.id = e.department_id), false))`

// SetWorkAnywhere mengizinkan/mencabut presensi bebas lokasi (WFH) untuk satu karyawan.
func (s *Service) SetWorkAnywhere(ctx context.Context, companyID, accountID, id uuid.UUID, on bool) (Employee, error) {
	var emp Employee
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var err error
		emp, err = scanEmployee(tx.QueryRow(ctx, `UPDATE employees SET work_anywhere=$3, updated_at=now() WHERE company_id=$1 AND id=$2 RETURNING `+employeeCols, companyID, id, on))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "employee.work_anywhere", "employee", id.String(), map[string]any{"work_anywhere": on})
	})
	return emp, err
}

// ResetDevice melepas ikatan perangkat karyawan agar bisa presensi dari perangkat baru (HR-ATT-04).
func (s *Service) ResetDevice(ctx context.Context, companyID, accountID, id uuid.UUID) error {
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE employees SET device_id=NULL, device_bound_at=NULL, updated_at=now() WHERE company_id=$1 AND id=$2`, companyID, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return activity.Log(ctx, tx, companyID, &accountID, "employee.device.reset", "employee", id.String(), map[string]any{})
	})
}

// MyPhoto membaca foto profil karyawan (data URL; kosong bila belum ada).
func (s *Service) MyPhoto(ctx context.Context, companyID, id uuid.UUID) (string, error) {
	var photo string
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT COALESCE(photo,'') FROM employees WHERE company_id=$1 AND id=$2`, companyID, id).Scan(&photo)
	})
	return photo, err
}

// SetMyPhoto mengganti foto profil karyawan milik akun; photo kosong = hapus.
func (s *Service) SetMyPhoto(ctx context.Context, companyID, accountID uuid.UUID, photo string) error {
	photo = strings.TrimSpace(photo)
	e := validate.Errors{}
	if photo != "" && !strings.HasPrefix(photo, "data:image/") {
		e.Add("photo", "foto harus berupa data URL gambar")
	} else if len(photo) > 700_000 {
		e.Add("photo", "ukuran foto terlalu besar (maks 700 KB)")
	}
	if !e.OK() {
		return &InputError{Fields: e}
	}
	ref, err := s.ResolveForAccount(ctx, companyID, accountID)
	if err != nil {
		return err
	}
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE employees SET photo=NULLIF($3,''), updated_at=now() WHERE company_id=$1 AND id=$2`, companyID, ref.ID, photo); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "employee.photo", "employee", ref.ID.String(), map[string]any{"removed": photo == ""})
	})
}

// SetMyContact mengubah telepon dan alamat karyawan milik akun.
func (s *Service) SetMyContact(ctx context.Context, companyID, accountID uuid.UUID, in ContactInput) error {
	in.Phone, in.Address = strings.TrimSpace(in.Phone), strings.TrimSpace(in.Address)
	e := validate.Errors{}
	validate.MaxLen(e, "phone", in.Phone, 30)
	validate.MaxLen(e, "address", in.Address, 500)
	if !e.OK() {
		return &InputError{Fields: e}
	}
	ref, err := s.ResolveForAccount(ctx, companyID, accountID)
	if err != nil {
		return err
	}
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE employees SET phone=NULLIF($3,''), address=NULLIF($4,''), updated_at=now() WHERE company_id=$1 AND id=$2`,
			companyID, ref.ID, in.Phone, in.Address); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "employee.contact", "employee", ref.ID.String(), map[string]any{})
	})
}

// GetRef dipakai modul lain untuk membaca data karyawan lewat service (bukan query langsung).
func (s *Service) GetRef(ctx context.Context, companyID, id uuid.UUID) (EmployeeRef, error) {
	var ref EmployeeRef
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT id, name, COALESCE(email,''), department_id, shift_id FROM employees WHERE company_id=$1 AND id=$2 AND status='active'`, companyID, id).
			Scan(&ref.ID, &ref.Name, &ref.Email, &ref.DepartmentID, &ref.ShiftID)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return EmployeeRef{}, ErrNotFound
	}
	return ref, err
}
