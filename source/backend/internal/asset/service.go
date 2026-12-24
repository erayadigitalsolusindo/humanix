package asset

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/clock"
	"eraya-hr/backend/internal/platform/validate"
)

type Service struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

func isUnique(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

const cols = `a.id, a.code, a.name, a.category, a.serial_no, to_char(a.purchase_date,'YYYY-MM-DD'), a.purchase_price,
	a.condition, COALESCE(a.notes,''), a.employee_id, e.name, a.assigned_at, a.created_at, a.updated_at,
	a.status, COALESCE(a.location,''), COALESCE(d.name,''), to_char(a.warranty_until,'YYYY-MM-DD'), a.useful_life_months,
	(SELECT COALESCE(SUM(m.cost),0)::bigint FROM asset_maintenance m WHERE m.asset_id=a.id),
	(SELECT to_char(m.next_service_date,'YYYY-MM-DD') FROM asset_maintenance m WHERE m.asset_id=a.id ORDER BY m.service_date DESC, m.created_at DESC LIMIT 1)`

const from = ` FROM assets a LEFT JOIN employees e ON e.id=a.employee_id LEFT JOIN departments d ON d.id=e.department_id `

func scan(row pgx.Row) (Asset, error) {
	var a Asset
	err := row.Scan(&a.ID, &a.Code, &a.Name, &a.Category, &a.SerialNo, &a.PurchaseDate, &a.PurchasePrice,
		&a.Condition, &a.Notes, &a.EmployeeID, &a.EmployeeName, &a.AssignedAt, &a.CreatedAt, &a.UpdatedAt,
		&a.Status, &a.Location, &a.Department, &a.WarrantyUntil, &a.UsefulLifeMonths, &a.MaintenanceCost, &a.NextServiceDate)
	a.BookValue = bookValue(a.PurchasePrice, a.PurchaseDate, a.UsefulLifeMonths, clock.Now().In(clock.Jakarta()))
	if errors.Is(err, pgx.ErrNoRows) {
		return a, ErrNotFound
	}
	return a, err
}

func getTx(ctx context.Context, tx pgx.Tx, companyID, id uuid.UUID) (Asset, error) {
	return scan(tx.QueryRow(ctx, `SELECT `+cols+from+`
		WHERE a.company_id=$1 AND a.id=$2`, companyID, id))
}

// List: daftar aset perusahaan; filter opsional karyawan, kategori, status assigned|available, dan kata kunci.
func (s *Service) List(ctx context.Context, companyID uuid.UUID, employeeID *uuid.UUID, category, status, search string) ([]Asset, error) {
	out := []Asset{}
	search = strings.TrimSpace(search)
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+cols+from+`
			WHERE a.company_id=$1
			  AND ($2::uuid IS NULL OR a.employee_id=$2)
			  AND ($3='' OR a.category=$3)
			  AND ($4='' OR ($4='assigned' AND a.employee_id IS NOT NULL) OR ($4='available' AND a.employee_id IS NULL AND a.status='active'))
			  AND ($5='' OR a.name ILIKE '%'||$5||'%' OR a.code ILIKE '%'||$5||'%' OR COALESCE(a.serial_no,'') ILIKE '%'||$5||'%')
			ORDER BY a.name, a.code LIMIT 5000`, companyID, employeeID, strings.TrimSpace(category), strings.TrimSpace(status), search)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			item, err := scan(rows)
			if err != nil {
				return err
			}
			out = append(out, item)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) Create(ctx context.Context, companyID, accountID uuid.UUID, in Input) (Asset, error) {
	normalize(&in)
	if e := in.validate(); !e.OK() {
		return Asset{}, &InputError{Fields: e}
	}
	var out Asset
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var id uuid.UUID
		err := tx.QueryRow(ctx, `INSERT INTO assets (company_id, code, name, category, serial_no, purchase_date, purchase_price, condition, notes, status, location, warranty_until, useful_life_months)
			VALUES ($1,$2,$3,$4,NULLIF($5,''),NULLIF($6,'')::date,$7,$8,NULLIF($9,''),COALESCE(NULLIF($10,''),'active'),NULLIF($11,''),NULLIF($12,'')::date,$13) RETURNING id`,
			companyID, in.Code, in.Name, in.Category, in.SerialNo, in.PurchaseDate, in.PurchasePrice, in.Condition, in.Notes, in.Status, in.Location, in.WarrantyUntil, in.UsefulLifeMonths).Scan(&id)
		if isUnique(err) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		out, err = getTx(ctx, tx, companyID, id)
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "asset.create", "asset", id.String(), map[string]any{"code": out.Code, "name": out.Name})
	})
	return out, err
}

func (s *Service) Update(ctx context.Context, companyID, accountID, id uuid.UUID, in Input) (Asset, error) {
	normalize(&in)
	if e := in.validate(); !e.OK() {
		return Asset{}, &InputError{Fields: e}
	}
	var out Asset
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var holder *uuid.UUID
		err := tx.QueryRow(ctx, `SELECT employee_id FROM assets WHERE company_id=$1 AND id=$2 FOR UPDATE`, companyID, id).Scan(&holder)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if holder != nil && in.Status == "disposed" {
			return ErrAssigned
		}
		_, err = tx.Exec(ctx, `UPDATE assets SET code=$3, name=$4, category=$5, serial_no=NULLIF($6,''),
			purchase_date=NULLIF($7,'')::date, purchase_price=$8, condition=$9, notes=NULLIF($10,''),
			status=COALESCE(NULLIF($11,''),status), location=NULLIF($12,''), warranty_until=NULLIF($13,'')::date, useful_life_months=$14, updated_at=now()
			WHERE company_id=$1 AND id=$2`,
			companyID, id, in.Code, in.Name, in.Category, in.SerialNo, in.PurchaseDate, in.PurchasePrice, in.Condition, in.Notes,
			in.Status, in.Location, in.WarrantyUntil, in.UsefulLifeMonths)
		if isUnique(err) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		out, err = getTx(ctx, tx, companyID, id)
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "asset.update", "asset", id.String(), map[string]any{"code": out.Code, "name": out.Name})
	})
	return out, err
}

func (s *Service) Delete(ctx context.Context, companyID, accountID, id uuid.UUID) error {
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var employeeID *uuid.UUID
		err := tx.QueryRow(ctx, `SELECT employee_id FROM assets WHERE company_id=$1 AND id=$2 FOR UPDATE`, companyID, id).Scan(&employeeID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if employeeID != nil {
			return ErrAssigned
		}
		if _, err := tx.Exec(ctx, `DELETE FROM assets WHERE company_id=$1 AND id=$2`, companyID, id); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "asset.delete", "asset", id.String(), nil)
	})
}

// Assign menyerahkan aset ke karyawan aktif; aset harus belum dipegang siapa pun.
func (s *Service) Assign(ctx context.Context, companyID, accountID, assetID uuid.UUID, in AssignInput) (Asset, error) {
	in.Note = strings.TrimSpace(in.Note)
	e := validate.Errors{}
	if in.EmployeeID == nil || *in.EmployeeID == uuid.Nil {
		e.Add("employee_id", "wajib diisi")
	}
	validate.MaxLen(e, "note", in.Note, 200)
	if !e.OK() {
		return Asset{}, &InputError{Fields: e}
	}
	var out Asset
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var holder *uuid.UUID
		var assetStatus string
		err := tx.QueryRow(ctx, `SELECT employee_id, status FROM assets WHERE company_id=$1 AND id=$2 FOR UPDATE`, companyID, assetID).Scan(&holder, &assetStatus)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if holder != nil {
			return ErrAssigned
		}
		if assetStatus != "active" {
			return ErrUnavailable
		}
		// Kunci baris karyawan agar status aktif tidak berubah di tengah serah terima.
		var status string
		err = tx.QueryRow(ctx, `SELECT status FROM employees WHERE company_id=$1 AND id=$2 FOR SHARE`,
			companyID, *in.EmployeeID).Scan(&status)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrEmployeeNotFound
		}
		if err != nil {
			return err
		}
		if status != "active" {
			return ErrEmployeeNotFound
		}
		if _, err := tx.Exec(ctx, `UPDATE assets SET employee_id=$3, assigned_at=now(), updated_at=now() WHERE company_id=$1 AND id=$2`,
			companyID, assetID, *in.EmployeeID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO asset_assignments (company_id, asset_id, employee_id, note) VALUES ($1,$2,$3,NULLIF($4,''))`,
			companyID, assetID, *in.EmployeeID, in.Note); err != nil {
			if isUnique(err) {
				return ErrAssigned
			}
			return err
		}
		out, err = getTx(ctx, tx, companyID, assetID)
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "asset.assign", "asset", assetID.String(), map[string]any{"employee_id": in.EmployeeID.String()})
	})
	return out, err
}

// Return menarik aset dari karyawan dan menutup riwayat serah terima yang terbuka.
func (s *Service) Return(ctx context.Context, companyID, accountID, assetID uuid.UUID, in ReturnInput) (Asset, error) {
	in.Note = strings.TrimSpace(in.Note)
	e := validate.Errors{}
	validate.MaxLen(e, "note", in.Note, 200)
	if in.Condition != "" && !conditions[in.Condition] {
		e.Add("condition", "pilih good|fair|damaged")
	}
	if !e.OK() {
		return Asset{}, &InputError{Fields: e}
	}
	var out Asset
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var holder *uuid.UUID
		err := tx.QueryRow(ctx, `SELECT employee_id FROM assets WHERE company_id=$1 AND id=$2 FOR UPDATE`, companyID, assetID).Scan(&holder)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if holder == nil {
			return ErrNotAssigned
		}
		if _, err := tx.Exec(ctx, `UPDATE assets SET employee_id=NULL, assigned_at=NULL, condition=COALESCE(NULLIF($3,''),condition), updated_at=now() WHERE company_id=$1 AND id=$2`,
			companyID, assetID, in.Condition); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE asset_assignments SET returned_at=now(), return_condition=NULLIF($3,''), return_note=NULLIF($4,'')
			WHERE company_id=$1 AND asset_id=$2 AND returned_at IS NULL`, companyID, assetID, in.Condition, in.Note); err != nil {
			return err
		}
		out, err = getTx(ctx, tx, companyID, assetID)
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "asset.return", "asset", assetID.String(), map[string]any{"employee_id": holder.String()})
	})
	return out, err
}

// Assignments: riwayat serah terima terbaru, opsional per aset atau per karyawan.
func (s *Service) Assignments(ctx context.Context, companyID uuid.UUID, assetID, employeeID *uuid.UUID) ([]Assignment, error) {
	out := []Assignment{}
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT h.id, h.asset_id, a.code, a.name, h.employee_id, e.name, h.assigned_at, h.returned_at, COALESCE(h.note,''),
				COALESCE(h.return_condition,''), COALESCE(h.return_note,'')
			FROM asset_assignments h
			JOIN assets a ON a.id=h.asset_id
			JOIN employees e ON e.id=h.employee_id
			WHERE h.company_id=$1
			  AND ($2::uuid IS NULL OR h.asset_id=$2)
			  AND ($3::uuid IS NULL OR h.employee_id=$3)
			ORDER BY h.assigned_at DESC LIMIT 200`, companyID, assetID, employeeID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var h Assignment
			if err := rows.Scan(&h.ID, &h.AssetID, &h.AssetCode, &h.AssetName, &h.EmployeeID, &h.EmployeeName, &h.AssignedAt, &h.ReturnedAt, &h.Note, &h.ReturnCondition, &h.ReturnNote); err != nil {
				return err
			}
			out = append(out, h)
		}
		return rows.Err()
	})
	return out, err
}

const maintenanceCols = `id, to_char(service_date,'YYYY-MM-DD'), description, COALESCE(vendor,''), cost, to_char(next_service_date,'YYYY-MM-DD')`

// Maintenances: catatan perawatan satu aset, terbaru dulu.
func (s *Service) Maintenances(ctx context.Context, companyID, assetID uuid.UUID) ([]Maintenance, error) {
	var out []Maintenance
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+maintenanceCols+` FROM asset_maintenance WHERE company_id=$1 AND asset_id=$2 ORDER BY service_date DESC, created_at DESC`, companyID, assetID)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Maintenance])
		return err
	})
	return out, err
}

func (s *Service) AddMaintenance(ctx context.Context, companyID, accountID, assetID uuid.UUID, in MaintenanceInput) (Maintenance, error) {
	if e := in.validate(); !e.OK() {
		return Maintenance{}, &InputError{Fields: e}
	}
	var out Maintenance
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		if _, err := getTx(ctx, tx, companyID, assetID); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `INSERT INTO asset_maintenance (company_id, asset_id, service_date, description, vendor, cost, next_service_date)
			VALUES ($1,$2,$3::date,$4,NULLIF($5,''),$6,NULLIF($7,'')::date) RETURNING `+maintenanceCols,
			companyID, assetID, in.ServiceDate, in.Description, in.Vendor, in.Cost, in.NextServiceDate)
		if err != nil {
			return err
		}
		if out, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Maintenance]); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &accountID, "asset.maintenance.create", "asset", assetID.String(), map[string]any{"description": out.Description, "cost": out.Cost})
	})
	return out, err
}

func (s *Service) DeleteMaintenance(ctx context.Context, companyID, accountID, assetID, id uuid.UUID) error {
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM asset_maintenance WHERE company_id=$1 AND asset_id=$2 AND id=$3`, companyID, assetID, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return activity.Log(ctx, tx, companyID, &accountID, "asset.maintenance.delete", "asset", assetID.String(), map[string]any{"maintenance_id": id})
	})
}
