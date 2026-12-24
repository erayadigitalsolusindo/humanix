package org

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/httpx"
	"eraya-hr/backend/internal/platform/validate"
)

// ---- Validasi isian, dipakai saat menambah dan mengubah ----

func (in *BranchInput) check() error {
	in.Code, in.Name = strings.TrimSpace(in.Code), strings.TrimSpace(in.Name)
	e := validate.Errors{}
	validate.Required(e, "code", in.Code)
	validate.Required(e, "name", in.Name)
	validate.MaxLen(e, "code", in.Code, 40)
	validate.MaxLen(e, "name", in.Name, 150)
	if in.GeofenceRadiusM != nil && *in.GeofenceRadiusM <= 0 {
		e.Add("geofence_radius_m", "harus lebih dari 0")
	}
	if !e.OK() {
		return &InputError{Fields: e}
	}
	if in.Timezone == "" {
		in.Timezone = "Asia/Jakarta"
	}
	return nil
}

func (in *DepartmentInput) check() error {
	in.Code, in.Name = strings.TrimSpace(in.Code), strings.TrimSpace(in.Name)
	e := validate.Errors{}
	validate.Required(e, "code", in.Code)
	validate.Required(e, "name", in.Name)
	validate.MaxLen(e, "code", in.Code, 40)
	validate.MaxLen(e, "name", in.Name, 150)
	if !e.OK() {
		return &InputError{Fields: e}
	}
	return nil
}

func (in *PositionInput) check() error {
	in.Code, in.Name = strings.TrimSpace(in.Code), strings.TrimSpace(in.Name)
	e := validate.Errors{}
	validate.Required(e, "code", in.Code)
	validate.Required(e, "name", in.Name)
	validate.MaxLen(e, "code", in.Code, 40)
	validate.MaxLen(e, "name", in.Name, 150)
	if !e.OK() {
		return &InputError{Fields: e}
	}
	return nil
}

func (in *ShiftInput) check() error {
	in.Name = strings.TrimSpace(in.Name)
	e := validate.Errors{}
	validate.Required(e, "name", in.Name)
	validate.MaxLen(e, "name", in.Name, 100)
	if !hhmm.MatchString(in.StartTime) {
		e.Add("start_time", "format HH:MM")
	}
	if !hhmm.MatchString(in.EndTime) {
		e.Add("end_time", "format HH:MM")
	}
	if in.BreakMinutes < 0 {
		e.Add("break_minutes", "tidak boleh negatif")
	}
	if in.LateToleranceMinutes < 0 {
		e.Add("late_tolerance_minutes", "tidak boleh negatif")
	}
	days, ok := normalizeWorkDays(in.WorkDays)
	if !ok {
		e.Add("work_days", "berisi angka 1 (Senin) sampai 7 (Minggu)")
	}
	in.WorkDays = days
	if !e.OK() {
		return &InputError{Fields: e}
	}
	return nil
}

func (in *HolidayInput) check() error {
	in.Name = strings.TrimSpace(in.Name)
	e := validate.Errors{}
	validate.Required(e, "name", in.Name)
	validate.MaxLen(e, "name", in.Name, 150)
	if _, err := time.Parse("2006-01-02", in.Date); err != nil {
		e.Add("date", "format YYYY-MM-DD")
	}
	if !e.OK() {
		return &InputError{Fields: e}
	}
	return nil
}

func (in *LocationInput) check() error {
	in.Name = strings.TrimSpace(in.Name)
	e := validate.Errors{}
	validate.Required(e, "name", in.Name)
	validate.MaxLen(e, "name", in.Name, 150)
	if in.Latitude < -90 || in.Latitude > 90 {
		e.Add("latitude", "harus antara -90 dan 90")
	}
	if in.Longitude < -180 || in.Longitude > 180 {
		e.Add("longitude", "harus antara -180 dan 180")
	}
	if in.RadiusM <= 0 {
		in.RadiusM = 100
	}
	if !e.OK() {
		return &InputError{Fields: e}
	}
	return nil
}

// refExists: rujukan opsional harus milik perusahaan yang sama.
func refExists(ctx context.Context, tx pgx.Tx, table string, companyID uuid.UUID, id *uuid.UUID) error {
	if id == nil {
		return nil
	}
	var ok bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM `+table+` WHERE company_id = $1 AND id = $2)`, companyID, *id).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

// checkPositionParent: jenjang jabatan hanya di dalam satu departemen; antar departemen diatur lewat induk departemen.
func checkPositionParent(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, in PositionInput) error {
	if in.ParentID == nil {
		return nil
	}
	var ok bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM positions WHERE company_id=$1 AND id=$2 AND department_id IS NOT DISTINCT FROM $3)`, companyID, *in.ParentID, in.DepartmentID).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return &InputError{Fields: map[string]string{"parent_id": "harus jabatan di departemen yang sama"}}
	}
	return nil
}

// checkLoop: induk tidak boleh data itu sendiri atau turunannya, supaya struktur tidak melingkar.
func checkLoop(ctx context.Context, tx pgx.Tx, table string, companyID, id uuid.UUID, parent *uuid.UUID) error {
	if parent == nil {
		return nil
	}
	var loop bool
	if err := tx.QueryRow(ctx, `WITH RECURSIVE sub AS (
			SELECT id FROM `+table+` WHERE company_id=$1 AND id=$2
			UNION SELECT c.id FROM `+table+` c JOIN sub ON c.parent_id=sub.id WHERE c.company_id=$1)
		SELECT EXISTS (SELECT 1 FROM sub WHERE id=$3)`, companyID, id, *parent).Scan(&loop); err != nil {
		return err
	}
	if loop {
		return &InputError{Fields: map[string]string{"parent_id": "tidak boleh data itu sendiri atau turunannya"}}
	}
	return nil
}

// ---- Ubah (mengganti semua isian) ----

func (s *Service) UpdateBranch(ctx context.Context, companyID, actorID, id uuid.UUID, in BranchInput) error {
	if err := in.check(); err != nil {
		return err
	}
	return s.update(ctx, companyID, actorID, id, branchDel, in.IsActive, nil,
		`code=$3, name=$4, address=NULLIF($5,''), timezone=$6, latitude=$7, longitude=$8, geofence_radius_m=$9`,
		in.Code, in.Name, in.Address, in.Timezone, in.Latitude, in.Longitude, in.GeofenceRadiusM)
}

func (s *Service) UpdateDepartment(ctx context.Context, companyID, actorID, id uuid.UUID, in DepartmentInput) error {
	if err := in.check(); err != nil {
		return err
	}
	return s.update(ctx, companyID, actorID, id, departmentDel, in.IsActive, func(tx pgx.Tx) error {
		if err := refExists(ctx, tx, "departments", companyID, in.ParentID); err != nil {
			return err
		}
		return checkLoop(ctx, tx, "departments", companyID, id, in.ParentID)
	}, `code=$3, name=$4, parent_id=$5`, in.Code, in.Name, in.ParentID)
}

func (s *Service) UpdatePosition(ctx context.Context, companyID, actorID, id uuid.UUID, in PositionInput) error {
	if err := in.check(); err != nil {
		return err
	}
	return s.update(ctx, companyID, actorID, id, positionDel, in.IsActive, func(tx pgx.Tx) error {
		if err := refExists(ctx, tx, "departments", companyID, in.DepartmentID); err != nil {
			return err
		}
		if err := checkPositionParent(ctx, tx, companyID, in); err != nil {
			return err
		}
		if err := checkLoop(ctx, tx, "positions", companyID, id, in.ParentID); err != nil {
			return err
		}
		var moved bool
		if err := tx.QueryRow(ctx, `SELECT department_id IS DISTINCT FROM $3 FROM positions WHERE company_id=$1 AND id=$2`, companyID, id, in.DepartmentID).Scan(&moved); err != nil || !moved {
			return err
		}
		// Pindah departemen tidak boleh meninggalkan jabatan bawahan di departemen lama.
		return checkUsage(ctx, tx, companyID, id, []usage{{"jabatan bawahan", "positions", "parent_id=$2"}})
	}, `code=$3, name=$4, department_id=$5, parent_id=$6`, in.Code, in.Name, in.DepartmentID, in.ParentID)
}

// UpdateShift: telat dan jam kerja pada catatan presensi yang sudah ada tidak dihitung ulang.
func (s *Service) UpdateShift(ctx context.Context, companyID, actorID, id uuid.UUID, in ShiftInput) error {
	if err := in.check(); err != nil {
		return err
	}
	return s.update(ctx, companyID, actorID, id, shiftDel, in.IsActive, nil,
		`name=$3, start_time=$4::time, end_time=$5::time, break_minutes=$6, late_tolerance_minutes=$7, work_days=$8::smallint[]`,
		in.Name, in.StartTime, in.EndTime, in.BreakMinutes, in.LateToleranceMinutes, in.WorkDays)
}

func (s *Service) UpdateHoliday(ctx context.Context, companyID, actorID, id uuid.UUID, in HolidayInput) error {
	if err := in.check(); err != nil {
		return err
	}
	return s.update(ctx, companyID, actorID, id, holidayDel, nil, func(tx pgx.Tx) error {
		var date string
		err := tx.QueryRow(ctx, `SELECT to_char(date,'YYYY-MM-DD') FROM holidays WHERE company_id=$1 AND id=$2`, companyID, id).Scan(&date)
		if err != nil || date == in.Date {
			return err
		}
		// Pindah tanggal mengubah hari kerja di bulan asal dan bulan tujuan; keduanya belum boleh final.
		if err := checkUsage(ctx, tx, companyID, id, holidayDel.usages); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE holidays SET date=$3 WHERE company_id=$1 AND id=$2`, companyID, id, in.Date); err != nil {
			return err
		}
		return checkUsage(ctx, tx, companyID, id, holidayDel.usages)
	}, `name=$3`, in.Name)
}

func (s *Service) UpdateLocation(ctx context.Context, companyID, actorID, id uuid.UUID, in LocationInput) error {
	if err := in.check(); err != nil {
		return err
	}
	return s.update(ctx, companyID, actorID, id, locationDel, in.IsActive, func(tx pgx.Tx) error {
		return refExists(ctx, tx, "branches", companyID, in.BranchID)
	}, `branch_id=$3, name=$4, latitude=$5, longitude=$6, radius_m=$7`,
		in.BranchID, in.Name, in.Latitude, in.Longitude, in.RadiusM)
}

// update menyimpan isian dan status aktif dalam satu transaksi. set memakai $3 dst.; before = cek tambahan (boleh nil).
func (s *Service) update(ctx context.Context, companyID, actorID, id uuid.UUID, d deletable, active *bool, before func(pgx.Tx) error, set string, args ...any) error {
	err := db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		// Data berjenjang dikunci seluruhnya: dua perubahan induk bersamaan bisa membentuk lingkaran.
		lock := ` AND id=$2`
		if d.table == departmentDel.table || d.table == positionDel.table {
			lock = ` AND $2::uuid IS NOT NULL ORDER BY id`
		}
		if _, err := tx.Exec(ctx, `SELECT 1 FROM `+d.table+` WHERE company_id=$1`+lock+` FOR UPDATE`, companyID, id); err != nil {
			return err
		}
		if err := refExists(ctx, tx, d.table, companyID, &id); err != nil {
			return err
		}
		if before != nil {
			if err := before(tx); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE `+d.table+` SET `+set+` WHERE company_id=$1 AND id=$2`, append([]any{companyID, id}, args...)...); err != nil {
			return err
		}
		if active != nil {
			tag, err := tx.Exec(ctx, `UPDATE `+d.table+` SET is_active=$3 WHERE company_id=$1 AND id=$2 AND is_active<>$3`, companyID, id, *active)
			if err != nil {
				return err
			}
			if !*active && tag.RowsAffected() > 0 {
				if err := checkUsage(ctx, tx, companyID, id, d.active); err != nil {
					return err
				}
			}
		}
		var after map[string]any
		if err := tx.QueryRow(ctx, `SELECT to_jsonb(t) - 'company_id' FROM `+d.table+` t WHERE company_id=$1 AND id=$2`, companyID, id).Scan(&after); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &actorID, "org."+d.entity+".update", d.entity, id.String(), after)
	})
	if isUnique(err) {
		return ErrConflict
	}
	return err
}

func update[T any](save func(ctx context.Context, companyID, actorID, id uuid.UUID, in T) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := auth.From(r.Context())
		id, err := uuid.Parse(chi.URLParam(r, "id"))
		if err != nil {
			httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id tidak valid.", nil)
			return
		}
		var in T
		if err := httpx.Decode(r, &in); err != nil {
			httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
			return
		}
		if err := save(r.Context(), p.CompanyID, p.AccountID, id, in); err != nil {
			writeErr(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
