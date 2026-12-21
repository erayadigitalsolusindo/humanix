package personnel

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/validate"
)

var (
	ErrFieldNotFound = errors.New("field khusus tidak ditemukan")
	ErrFieldConflict = errors.New("key field sudah dipakai")
)

var fieldKeyRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)

var fieldTypes = map[string]bool{"text": true, "number": true, "date": true, "select": true, "file": true}

// FieldDef definisi field khusus karyawan milik perusahaan.
type FieldDef struct {
	ID        uuid.UUID `json:"id"`
	Key       string    `json:"key"`
	Label     string    `json:"label"`
	FieldType string    `json:"field_type"`
	Options   []string  `json:"options"`
	Required  bool      `json:"required"`
	SortOrder int       `json:"sort_order"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type FieldDefInput struct {
	Key       string   `json:"key"`
	Label     string   `json:"label"`
	FieldType string   `json:"field_type"`
	Options   []string `json:"options"`
	Required  bool     `json:"required"`
	SortOrder int      `json:"sort_order"`
	Active    *bool    `json:"active"`
}

func (in *FieldDefInput) normalize() {
	in.Key = strings.ToLower(strings.TrimSpace(in.Key))
	in.Label = strings.TrimSpace(in.Label)
	in.FieldType = strings.ToLower(strings.TrimSpace(in.FieldType))
	if in.FieldType == "" {
		in.FieldType = "text"
	}
	opts := make([]string, 0, len(in.Options))
	seen := map[string]bool{}
	for _, o := range in.Options {
		o = strings.TrimSpace(o)
		if o == "" || seen[strings.ToLower(o)] {
			continue
		}
		seen[strings.ToLower(o)] = true
		opts = append(opts, o)
	}
	in.Options = opts
	if in.FieldType != "select" {
		in.Options = []string{}
	}
}

func (in *FieldDefInput) validate(creating bool) validate.Errors {
	e := validate.Errors{}
	if creating {
		if !fieldKeyRe.MatchString(in.Key) {
			e.Add("key", "huruf kecil, angka, garis bawah; diawali huruf; maks 40")
		}
		if !fieldTypes[in.FieldType] {
			e.Add("field_type", "nilai tidak dikenal")
		}
	}
	validate.Required(e, "label", in.Label)
	validate.MaxLen(e, "label", in.Label, 100)
	if in.FieldType == "select" && len(in.Options) == 0 {
		e.Add("options", "wajib minimal satu pilihan")
	}
	if len(in.Options) > 50 {
		e.Add("options", "maks 50 pilihan")
	}
	for _, o := range in.Options {
		validate.MaxLen(e, "options", o, 100)
	}
	return e
}

// FieldValue: definisi field aktif + nilai milik karyawan (kosong bila belum diisi).
type FieldValue struct {
	FieldDef
	Value string `json:"value"`
}

const fieldDefCols = `id, key, label, field_type, options, required, sort_order, active, created_at, updated_at`

func scanFieldDef(row pgx.Row) (FieldDef, error) {
	var f FieldDef
	err := row.Scan(&f.ID, &f.Key, &f.Label, &f.FieldType, &f.Options, &f.Required, &f.SortOrder, &f.Active, &f.CreatedAt, &f.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return f, ErrFieldNotFound
	}
	if f.Options == nil {
		f.Options = []string{}
	}
	return f, err
}

func collectFieldDefs(rows pgx.Rows) ([]FieldDef, error) {
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (FieldDef, error) { return scanFieldDef(r) })
}

// ListFieldDefs: semua definisi field perusahaan (termasuk nonaktif).
func (s *Service) ListFieldDefs(ctx context.Context, companyID uuid.UUID) ([]FieldDef, error) {
	out := []FieldDef{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+fieldDefCols+` FROM employee_field_defs WHERE company_id=$1 ORDER BY sort_order, label`, companyID)
		if err != nil {
			return err
		}
		out, err = collectFieldDefs(rows)
		return err
	})
	return out, err
}

func (s *Service) CreateFieldDef(ctx context.Context, companyID, accountID uuid.UUID, in FieldDefInput) (FieldDef, error) {
	in.normalize()
	if e := in.validate(true); !e.OK() {
		return FieldDef{}, &InputError{Fields: e}
	}
	active := true
	if in.Active != nil {
		active = *in.Active
	}
	var f FieldDef
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var err error
		f, err = scanFieldDef(tx.QueryRow(ctx, `INSERT INTO employee_field_defs (company_id, key, label, field_type, options, required, sort_order, active)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING `+fieldDefCols,
			companyID, in.Key, in.Label, in.FieldType, in.Options, in.Required, in.SortOrder, active))
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return ErrFieldConflict
			}
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "employee.field.def.create", "employee_field_def", f.ID.String(),
			map[string]any{"key": f.Key, "field_type": f.FieldType})
	})
	return f, err
}

// UpdateFieldDef: key dan tipe field tetap; hanya label, pilihan, wajib, urutan, aktif yang bisa diubah.
func (s *Service) UpdateFieldDef(ctx context.Context, companyID, accountID, id uuid.UUID, in FieldDefInput) (FieldDef, error) {
	var f FieldDef
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		cur, err := scanFieldDef(tx.QueryRow(ctx, `SELECT `+fieldDefCols+` FROM employee_field_defs WHERE company_id=$1 AND id=$2`, companyID, id))
		if err != nil {
			return err
		}
		in.Key, in.FieldType = cur.Key, cur.FieldType
		in.normalize()
		if e := in.validate(false); !e.OK() {
			return &InputError{Fields: e}
		}
		active := cur.Active
		if in.Active != nil {
			active = *in.Active
		}
		f, err = scanFieldDef(tx.QueryRow(ctx, `UPDATE employee_field_defs SET label=$3, options=$4, required=$5, sort_order=$6, active=$7, updated_at=now()
			WHERE company_id=$1 AND id=$2 RETURNING `+fieldDefCols,
			companyID, id, in.Label, in.Options, in.Required, in.SortOrder, active))
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "employee.field.def.update", "employee_field_def", id.String(),
			map[string]any{"key": f.Key, "active": f.Active})
	})
	return f, err
}

// DeleteFieldDef menghapus definisi beserta seluruh nilainya (cascade).
func (s *Service) DeleteFieldDef(ctx context.Context, companyID, accountID, id uuid.UUID) error {
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM employee_field_defs WHERE company_id=$1 AND id=$2`, companyID, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrFieldNotFound
		}
		return activity.Log(ctx, tx, companyID, &accountID, "employee.field.def.delete", "employee_field_def", id.String(), nil)
	})
}

func collectFieldValues(ctx context.Context, tx pgx.Tx, companyID, employeeID uuid.UUID) ([]FieldValue, error) {
	rows, err := tx.Query(ctx, `SELECT d.id, d.key, d.label, d.field_type, d.options, d.required, d.sort_order, d.active, d.created_at, d.updated_at,
		COALESCE(v.value,'') FROM employee_field_defs d
		LEFT JOIN employee_field_values v ON v.field_id=d.id AND v.employee_id=$2 AND v.company_id=$1
		WHERE d.company_id=$1 AND d.active ORDER BY d.sort_order, d.label`, companyID, employeeID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (FieldValue, error) {
		var f FieldValue
		err := r.Scan(&f.ID, &f.Key, &f.Label, &f.FieldType, &f.Options, &f.Required, &f.SortOrder, &f.Active, &f.CreatedAt, &f.UpdatedAt, &f.Value)
		if f.Options == nil {
			f.Options = []string{}
		}
		return f, err
	})
}

// FieldMatrix: field aktif + nilai semua karyawan (untuk kolom tambahan di daftar karyawan).
// Nilai tipe file ditampilkan sebagai judul dokumen.
type FieldMatrix struct {
	Fields []FieldDef                   `json:"fields"`
	Values map[string]map[string]string `json:"values"`
}

func (s *Service) FieldMatrix(ctx context.Context, companyID uuid.UUID) (FieldMatrix, error) {
	out := FieldMatrix{Fields: []FieldDef{}, Values: map[string]map[string]string{}}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+fieldDefCols+` FROM employee_field_defs WHERE company_id=$1 AND active ORDER BY sort_order, label`, companyID)
		if err != nil {
			return err
		}
		if out.Fields, err = collectFieldDefs(rows); err != nil {
			return err
		}
		rows, err = tx.Query(ctx, `SELECT v.employee_id, d.key,
			CASE WHEN d.field_type='file' THEN COALESCE(doc.title,'') ELSE v.value END
			FROM employee_field_values v
			JOIN employee_field_defs d ON d.id=v.field_id AND d.company_id=v.company_id
			LEFT JOIN employee_documents doc ON d.field_type='file' AND doc.company_id=v.company_id
				AND doc.employee_id=v.employee_id AND doc.id::text=v.value
			WHERE v.company_id=$1 AND d.active AND v.value <> ''`, companyID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var empID uuid.UUID
			var key, val string
			if err := rows.Scan(&empID, &key, &val); err != nil {
				return err
			}
			if val == "" {
				continue
			}
			if out.Values[empID.String()] == nil {
				out.Values[empID.String()] = map[string]string{}
			}
			out.Values[empID.String()][key] = val
		}
		return rows.Err()
	})
	return out, err
}

// EmployeeFields: field aktif perusahaan beserta nilai karyawan.
func (s *Service) EmployeeFields(ctx context.Context, companyID, employeeID uuid.UUID) ([]FieldValue, error) {
	out := []FieldValue{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if err := employeeExists(ctx, tx, companyID, employeeID); err != nil {
			return err
		}
		var err error
		out, err = collectFieldValues(ctx, tx, companyID, employeeID)
		return err
	})
	return out, err
}

// SetEmployeeFields: simpan nilai field karyawan. key = id field; nilai kosong menghapus isian.
func (s *Service) SetEmployeeFields(ctx context.Context, companyID, accountID, employeeID uuid.UUID, values map[string]string) ([]FieldValue, error) {
	var out []FieldValue
	fieldErr := func(e validate.Errors) error { return &InputError{Fields: e} }
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if err := employeeExists(ctx, tx, companyID, employeeID); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT `+fieldDefCols+` FROM employee_field_defs WHERE company_id=$1 AND active ORDER BY sort_order, label`, companyID)
		if err != nil {
			return err
		}
		defs, err := collectFieldDefs(rows)
		if err != nil {
			return err
		}
		clean := map[uuid.UUID]string{}
		e := validate.Errors{}
		for _, d := range defs {
			val := strings.TrimSpace(values[d.ID.String()])
			if len([]rune(val)) > 500 {
				e.Add(d.Key, "terlalu panjang")
				continue
			}
			switch d.FieldType {
			case "number":
				if val != "" {
					if _, err := strconv.ParseFloat(val, 64); err != nil {
						e.Add(d.Key, "harus angka")
					}
				}
			case "date":
				if val != "" && !validDate(val) {
					e.Add(d.Key, "format YYYY-MM-DD")
				}
			case "select":
				if val != "" {
					ok := false
					for _, o := range d.Options {
						if o == val {
							ok = true
							break
						}
					}
					if !ok {
						e.Add(d.Key, "pilihan tidak dikenal")
					}
				}
			case "file":
				if val != "" {
					docID, err := uuid.Parse(val)
					if err != nil {
						e.Add(d.Key, "dokumen tidak valid")
					} else {
						var exists bool
						if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM employee_documents WHERE company_id=$1 AND employee_id=$2 AND id=$3)`,
							companyID, employeeID, docID).Scan(&exists); err != nil {
							return err
						}
						if !exists {
							e.Add(d.Key, "dokumen tidak ditemukan")
						}
					}
				}
			}
			if d.Required && val == "" {
				e.Add(d.Key, "wajib diisi")
			}
			if _, ok := e[d.Key]; !ok && val != "" {
				clean[d.ID] = val
			}
		}
		if !e.OK() {
			return fieldErr(e)
		}
		for _, d := range defs {
			if val, ok := clean[d.ID]; ok {
				if _, err := tx.Exec(ctx, `INSERT INTO employee_field_values (company_id, employee_id, field_id, value) VALUES ($1,$2,$3,$4)
					ON CONFLICT (employee_id, field_id) DO UPDATE SET value=EXCLUDED.value, updated_at=now()`, companyID, employeeID, d.ID, val); err != nil {
					return err
				}
			} else {
				if _, err := tx.Exec(ctx, `DELETE FROM employee_field_values WHERE company_id=$1 AND employee_id=$2 AND field_id=$3`, companyID, employeeID, d.ID); err != nil {
					return err
				}
			}
		}
		if err := activity.Log(ctx, tx, companyID, &accountID, "employee.field.update", "employee", employeeID.String(),
			map[string]any{"filled": len(clean)}); err != nil {
			return err
		}
		out, err = collectFieldValues(ctx, tx, companyID, employeeID)
		return err
	})
	return out, err
}
