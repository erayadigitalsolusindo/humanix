package personnel

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/clock"
)

type Service struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// employeeExists: FK tidak melewati RLS, jadi karyawan dicek eksplisit di perusahaan yang sama.
func employeeExists(ctx context.Context, tx pgx.Tx, companyID, employeeID uuid.UUID) error {
	var ok bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM employees WHERE company_id=$1 AND id=$2)`, companyID, employeeID).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return ErrEmployeeNotFound
	}
	return nil
}

const docCols = `d.id, d.employee_id, e.name, d.doc_type, d.title, d.doc_number, to_char(d.issued_on,'YYYY-MM-DD'), to_char(d.expires_on,'YYYY-MM-DD'),
	d.notes, d.file_name, d.size_bytes, COALESCE(d.expires_on < $2::date, false), d.created_at, d.updated_at`

func scanDoc(row pgx.Row) (Document, error) {
	var d Document
	err := row.Scan(&d.ID, &d.EmployeeID, &d.EmployeeName, &d.DocType, &d.Title, &d.DocNumber, &d.IssuedOn, &d.ExpiresOn,
		&d.Notes, &d.FileName, &d.SizeBytes, &d.Expired, &d.CreatedAt, &d.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, ErrNotFound
	}
	return d, err
}

func today() string { return clock.DateIn(clock.Now(), clock.Jakarta()) }

func collectDocs(rows pgx.Rows) ([]Document, error) {
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Document, error) { return scanDoc(r) })
}

func (s *Service) ListDocuments(ctx context.Context, companyID, employeeID uuid.UUID) ([]Document, error) {
	out := []Document{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if err := employeeExists(ctx, tx, companyID, employeeID); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT `+docCols+` FROM employee_documents d JOIN employees e ON e.id=d.employee_id
			WHERE d.company_id=$1 AND d.employee_id=$3 ORDER BY d.doc_type, d.created_at DESC`, companyID, today(), employeeID)
		if err != nil {
			return err
		}
		out, err = collectDocs(rows)
		return err
	})
	return out, err
}

// ListExpiring: dokumen yang sudah lewat atau kedaluwarsa dalam `days` hari ke depan (karyawan aktif saja).
func (s *Service) ListExpiring(ctx context.Context, companyID uuid.UUID, days int) ([]Document, error) {
	out := []Document{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+docCols+` FROM employee_documents d JOIN employees e ON e.id=d.employee_id
			WHERE d.company_id=$1 AND e.status='active' AND d.expires_on IS NOT NULL AND d.expires_on <= $2::date + $3::int
			ORDER BY d.expires_on, e.name LIMIT 500`, companyID, today(), days)
		if err != nil {
			return err
		}
		out, err = collectDocs(rows)
		return err
	})
	return out, err
}

func (s *Service) getDoc(ctx context.Context, tx pgx.Tx, companyID, employeeID, id uuid.UUID) (Document, error) {
	return scanDoc(tx.QueryRow(ctx, `SELECT `+docCols+` FROM employee_documents d JOIN employees e ON e.id=d.employee_id
		WHERE d.company_id=$1 AND d.employee_id=$3 AND d.id=$4`, companyID, today(), employeeID, id))
}

func (s *Service) CreateDocument(ctx context.Context, companyID, accountID, employeeID uuid.UUID, in DocumentInput) (Document, error) {
	in.normalize()
	if e := in.validate(true); !e.OK() {
		return Document{}, &InputError{Fields: e}
	}
	var d Document
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if err := employeeExists(ctx, tx, companyID, employeeID); err != nil {
			return err
		}
		var id uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO employee_documents (company_id, employee_id, doc_type, title, doc_number, issued_on, expires_on, notes, file_name, content, size_bytes, created_by)
			VALUES ($1,$2,$3,$4,$5,NULLIF($6,'')::date,NULLIF($7,'')::date,$8,$9,$10,$11,$12) RETURNING id`,
			companyID, employeeID, in.DocType, in.Title, in.DocNumber, in.IssuedOn, in.ExpiresOn, in.Notes, in.FileName, in.Content, approxBytes(in.Content), accountID).Scan(&id); err != nil {
			return err
		}
		var err error
		if d, err = s.getDoc(ctx, tx, companyID, employeeID, id); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "employee.document.create", "employee", employeeID.String(),
			map[string]any{"document_id": id, "doc_type": in.DocType, "title": in.Title})
	})
	return d, err
}

func (s *Service) UpdateDocument(ctx context.Context, companyID, accountID, employeeID, id uuid.UUID, in DocumentInput) (Document, error) {
	in.normalize()
	if e := in.validate(false); !e.OK() {
		return Document{}, &InputError{Fields: e}
	}
	var d Document
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE employee_documents SET doc_type=$4, title=$5, doc_number=$6, issued_on=NULLIF($7,'')::date, expires_on=NULLIF($8,'')::date, notes=$9,
			file_name=CASE WHEN $10='' THEN file_name ELSE $11 END, content=CASE WHEN $10='' THEN content ELSE $10 END,
			size_bytes=CASE WHEN $10='' THEN size_bytes ELSE $12 END, updated_at=now()
			WHERE company_id=$1 AND employee_id=$2 AND id=$3`,
			companyID, employeeID, id, in.DocType, in.Title, in.DocNumber, in.IssuedOn, in.ExpiresOn, in.Notes, in.Content, in.FileName, approxBytes(in.Content))
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		if d, err = s.getDoc(ctx, tx, companyID, employeeID, id); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "employee.document.update", "employee", employeeID.String(),
			map[string]any{"document_id": id, "file_replaced": in.Content != ""})
	})
	return d, err
}

func (s *Service) DeleteDocument(ctx context.Context, companyID, accountID, employeeID, id uuid.UUID) error {
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		// Field khusus bertipe file yang menunjuk dokumen ini dikosongkan.
		if _, err := tx.Exec(ctx, `UPDATE employee_field_values SET value='', updated_at=now() WHERE company_id=$1 AND employee_id=$2 AND value=$3`,
			companyID, employeeID, id.String()); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `DELETE FROM employee_documents WHERE company_id=$1 AND employee_id=$2 AND id=$3`, companyID, employeeID, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return activity.Log(ctx, tx, companyID, &accountID, "employee.document.delete", "employee", employeeID.String(), map[string]any{"document_id": id})
	})
}

// DocumentContent mengembalikan nama berkas dan data URL.
func (s *Service) DocumentContent(ctx context.Context, companyID, employeeID, id uuid.UUID) (fileName, content string, err error) {
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT file_name, content FROM employee_documents WHERE company_id=$1 AND employee_id=$2 AND id=$3`,
			companyID, employeeID, id).Scan(&fileName, &content)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNotFound
	}
	return fileName, content, err
}

const famCols = `id, employee_id, name, relation, nik, to_char(birth_date,'YYYY-MM-DD'), gender, is_dependent, bpjs_covered, notes, created_at, updated_at`

func scanFam(row pgx.Row) (FamilyMember, error) {
	var m FamilyMember
	err := row.Scan(&m.ID, &m.EmployeeID, &m.Name, &m.Relation, &m.NIK, &m.BirthDate, &m.Gender, &m.IsDependent, &m.BPJSCovered, &m.Notes, &m.CreatedAt, &m.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return m, ErrNotFound
	}
	return m, err
}

func (s *Service) Family(ctx context.Context, companyID, employeeID uuid.UUID) (FamilySummary, error) {
	sum := FamilySummary{Items: []FamilyMember{}}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var gender string
		err := tx.QueryRow(ctx, `SELECT COALESCE(ptkp_status,''), COALESCE(gender,''), bpjs_family_extra FROM employees WHERE company_id=$1 AND id=$2`,
			companyID, employeeID).Scan(&sum.CurrentPTKP, &gender, &sum.CurrentBPJSFamilyExtra)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrEmployeeNotFound
		} else if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT `+famCols+` FROM employee_family_members WHERE company_id=$1 AND employee_id=$2
			ORDER BY array_position(ARRAY['spouse','child','parent','sibling','other'], relation), birth_date NULLS LAST, name`, companyID, employeeID)
		if err != nil {
			return err
		}
		if sum.Items, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (FamilyMember, error) { return scanFam(r) }); err != nil {
			return err
		}
		sum.Dependents, sum.SuggestedPTKP, sum.SuggestedBPJSFamilyExtra = suggest(sum.Items, gender)
		return nil
	})
	return sum, err
}

func (s *Service) CreateFamily(ctx context.Context, companyID, accountID, employeeID uuid.UUID, in FamilyInput) (FamilyMember, error) {
	if e := in.validate(); !e.OK() {
		return FamilyMember{}, &InputError{Fields: e}
	}
	var m FamilyMember
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if err := employeeExists(ctx, tx, companyID, employeeID); err != nil {
			return err
		}
		var err error
		m, err = scanFam(tx.QueryRow(ctx, `INSERT INTO employee_family_members (company_id, employee_id, name, relation, nik, birth_date, gender, is_dependent, bpjs_covered, notes)
			VALUES ($1,$2,$3,$4,$5,NULLIF($6,'')::date,$7,$8,$9,$10) RETURNING `+famCols,
			companyID, employeeID, in.Name, in.Relation, in.NIK, in.BirthDate, in.Gender, in.IsDependent, in.BPJSCovered, in.Notes))
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "employee.family.create", "employee", employeeID.String(),
			map[string]any{"family_id": m.ID, "relation": m.Relation})
	})
	return m, err
}

func (s *Service) UpdateFamily(ctx context.Context, companyID, accountID, employeeID, id uuid.UUID, in FamilyInput) (FamilyMember, error) {
	if e := in.validate(); !e.OK() {
		return FamilyMember{}, &InputError{Fields: e}
	}
	var m FamilyMember
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var err error
		m, err = scanFam(tx.QueryRow(ctx, `UPDATE employee_family_members SET name=$4, relation=$5, nik=$6, birth_date=NULLIF($7,'')::date, gender=$8,
			is_dependent=$9, bpjs_covered=$10, notes=$11, updated_at=now() WHERE company_id=$1 AND employee_id=$2 AND id=$3 RETURNING `+famCols,
			companyID, employeeID, id, in.Name, in.Relation, in.NIK, in.BirthDate, in.Gender, in.IsDependent, in.BPJSCovered, in.Notes))
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "employee.family.update", "employee", employeeID.String(), map[string]any{"family_id": id})
	})
	return m, err
}

func (s *Service) DeleteFamily(ctx context.Context, companyID, accountID, employeeID, id uuid.UUID) error {
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM employee_family_members WHERE company_id=$1 AND employee_id=$2 AND id=$3`, companyID, employeeID, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return activity.Log(ctx, tx, companyID, &accountID, "employee.family.delete", "employee", employeeID.String(), map[string]any{"family_id": id})
	})
}
