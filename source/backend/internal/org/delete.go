package org

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/activity"
	"eraya-hr/backend/internal/auth"
	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/platform/httpx"
)

// InUseError: data masih dirujuk, mis. Usage = ["3 karyawan", "1 lowongan"].
type InUseError struct{ Usage []string }

func (e *InUseError) Error() string { return "masih dipakai: " + strings.Join(e.Usage, ", ") }

// usage menghitung perujuk; where memakai $2 = id data yang dihapus.
type usage struct{ label, table, where string }

// active: pemakai yang harus dipindah dulu sebelum data dinonaktifkan (riwayat boleh tetap merujuk).
type deletable struct {
	table, entity  string
	usages, active []usage
}

// FK ke tabel ini ON DELETE SET NULL/CASCADE, jadi perujuk harus dicek di sini:
// tanpa cek, penempatan, riwayat, dan alur persetujuan hilang diam-diam.
// Tabel baru yang merujuk salah satunya wajib ditambahkan di sini.
var (
	branchDel = deletable{"branches", "branch", []usage{
		{"karyawan", "employees", "branch_id=$2"},
		{"lokasi presensi", "attendance_locations", "branch_id=$2"},
		{"riwayat jabatan", "employee_career_history", "$2 IN (from_branch_id, to_branch_id)"},
	}, []usage{
		{"karyawan aktif", "employees", "branch_id=$2 AND status='active'"},
		{"lokasi presensi aktif", "attendance_locations", "branch_id=$2 AND is_active"},
	}}
	departmentDel = deletable{"departments", "department", []usage{
		{"karyawan", "employees", "department_id=$2"},
		{"sub-departemen", "departments", "parent_id=$2"},
		{"jabatan", "positions", "department_id=$2"},
		{"tahap alur persetujuan", "approval_flow_steps", "department_id=$2"},
		{"lowongan", "recruitment_vacancies", "department_id=$2"},
		{"indikator KPI", "kpi_indicators", "department_id=$2"},
		{"riwayat jabatan", "employee_career_history", "$2 IN (from_department_id, to_department_id)"},
	}, []usage{
		{"karyawan aktif", "employees", "department_id=$2 AND status='active'"},
		{"sub-departemen aktif", "departments", "parent_id=$2 AND is_active"},
		{"jabatan aktif", "positions", "department_id=$2 AND is_active"},
		{"lowongan belum ditutup", "recruitment_vacancies", "department_id=$2 AND status<>'closed'"},
		{"indikator KPI aktif", "kpi_indicators", "department_id=$2 AND is_active"},
	}}
	positionDel = deletable{"positions", "position", []usage{
		{"karyawan", "employees", "position_id=$2"},
		{"jabatan bawahan", "positions", "parent_id=$2"},
		{"lowongan", "recruitment_vacancies", "position_id=$2"},
		{"indikator KPI", "kpi_indicators", "position_id=$2"},
		{"riwayat jabatan", "employee_career_history", "$2 IN (from_position_id, to_position_id)"},
	}, []usage{
		{"karyawan aktif", "employees", "position_id=$2 AND status='active'"},
		{"jabatan bawahan aktif", "positions", "parent_id=$2 AND is_active"},
		{"lowongan belum ditutup", "recruitment_vacancies", "position_id=$2 AND status<>'closed'"},
		{"indikator KPI aktif", "kpi_indicators", "position_id=$2 AND is_active"},
	}}
	shiftDel = deletable{"shifts", "shift", []usage{
		{"karyawan", "employees", "shift_id=$2"},
		{"catatan presensi", "attendance_records", "shift_id=$2"},
	}, []usage{
		{"karyawan aktif", "employees", "shift_id=$2 AND status='active'"},
	}}
	// Hari libur menentukan potongan alpa: bulan yang gajinya sudah final tidak boleh berubah.
	holidayDel = deletable{"holidays", "holiday", []usage{
		{"payroll final di bulan itu", "payroll_runs", "run_type='monthly' AND status='finalized' AND period=(SELECT to_char(date,'YYYY-MM') FROM holidays WHERE id=$2)"},
	}, nil}
	locationDel = deletable{"attendance_locations", "attendance_location", []usage{
		{"catatan presensi", "attendance_records", "$2 IN (check_in_location_id, check_out_location_id)"},
	}, nil}
)

// Delete menghapus data organisasi hanya bila tidak dirujuk data lain.
func (s *Service) Delete(ctx context.Context, companyID, actorID, id uuid.UUID, d deletable) error {
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		// FOR UPDATE menahan perujuk baru (cek FK butuh KEY SHARE) sampai penghapusan selesai.
		var name string
		err := tx.QueryRow(ctx, `SELECT name FROM `+d.table+` WHERE company_id=$1 AND id=$2 FOR UPDATE`, companyID, id).Scan(&name)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := checkUsage(ctx, tx, companyID, id, d.usages); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM `+d.table+` WHERE company_id=$1 AND id=$2`, companyID, id); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &actorID, "org."+d.entity+".delete", d.entity, id.String(), map[string]any{"name": name})
	})
}

func checkUsage(ctx context.Context, tx pgx.Tx, companyID, id uuid.UUID, usages []usage) error {
	var used []string
	for _, u := range usages {
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM `+u.table+` WHERE company_id=$1 AND `+u.where, companyID, id).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			used = append(used, fmt.Sprintf("%d %s", n, u.label))
		}
	}
	if len(used) > 0 {
		return &InUseError{Usage: used}
	}
	return nil
}

// SetActive menonaktifkan/mengaktifkan data organisasi. Nonaktif = tidak bisa dipilih lagi (lokasi: tidak dipakai
// geofence), riwayat tetap utuh; ditolak bila masih dipakai karyawan atau data aktif.
func (s *Service) SetActive(ctx context.Context, companyID, actorID, id uuid.UUID, d deletable, active bool) error {
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE `+d.table+` SET is_active=$3 WHERE company_id=$1 AND id=$2`, companyID, id, active)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		if !active {
			if err := checkUsage(ctx, tx, companyID, id, d.active); err != nil {
				return err
			}
		}
		return activity.Log(ctx, tx, companyID, &actorID, "org."+d.entity+".active", d.entity, id.String(), map[string]any{"is_active": active})
	})
}

func (h *Handler) setActive(d deletable) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := auth.From(r.Context())
		id, err := uuid.Parse(chi.URLParam(r, "id"))
		if err != nil {
			httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id tidak valid.", nil)
			return
		}
		var in struct {
			IsActive *bool `json:"is_active"`
		}
		if err := httpx.Decode(r, &in); err != nil || in.IsActive == nil {
			httpx.Error(w, http.StatusBadRequest, "HR-REQ-001", "Body permintaan tidak valid.", nil)
			return
		}
		if err := h.svc.SetActive(r.Context(), p.CompanyID, p.AccountID, id, d, *in.IsActive); err != nil {
			writeErr(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func (h *Handler) delete(d deletable) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := auth.From(r.Context())
		id, err := uuid.Parse(chi.URLParam(r, "id"))
		if err != nil {
			httpx.Error(w, http.StatusBadRequest, "HR-REQ-002", "id tidak valid.", nil)
			return
		}
		if err := h.svc.Delete(r.Context(), p.CompanyID, p.AccountID, id, d); err != nil {
			writeErr(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
