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

type deletable struct {
	table, entity string
	usages        []usage
}

// FK ke tabel ini ON DELETE SET NULL/CASCADE, jadi perujuk harus dicek di sini:
// tanpa cek, penempatan, riwayat, dan alur persetujuan hilang diam-diam.
// Tabel baru yang merujuk salah satunya wajib ditambahkan di sini.
var (
	branchDel = deletable{"branches", "branch", []usage{
		{"karyawan", "employees", "branch_id=$2"},
		{"lokasi presensi", "attendance_locations", "branch_id=$2"},
		{"riwayat jabatan", "employee_career_history", "$2 IN (from_branch_id, to_branch_id)"},
	}}
	departmentDel = deletable{"departments", "department", []usage{
		{"karyawan", "employees", "department_id=$2"},
		{"sub-departemen", "departments", "parent_id=$2"},
		{"jabatan", "positions", "department_id=$2"},
		{"tahap alur persetujuan", "approval_flow_steps", "department_id=$2"},
		{"lowongan", "recruitment_vacancies", "department_id=$2"},
		{"riwayat jabatan", "employee_career_history", "$2 IN (from_department_id, to_department_id)"},
	}}
	positionDel = deletable{"positions", "position", []usage{
		{"karyawan", "employees", "position_id=$2"},
		{"lowongan", "recruitment_vacancies", "position_id=$2"},
		{"riwayat jabatan", "employee_career_history", "$2 IN (from_position_id, to_position_id)"},
	}}
	shiftDel = deletable{"shifts", "shift", []usage{
		{"karyawan", "employees", "shift_id=$2"},
		{"catatan presensi", "attendance_records", "shift_id=$2"},
	}}
	// Hari libur menentukan potongan alpa: bulan yang gajinya sudah final tidak boleh berubah.
	holidayDel = deletable{"holidays", "holiday", []usage{
		{"payroll final di bulan itu", "payroll_runs", "run_type='monthly' AND status='finalized' AND period=(SELECT to_char(date,'YYYY-MM') FROM holidays WHERE id=$2)"},
	}}
	locationDel = deletable{"attendance_locations", "attendance_location", []usage{
		{"catatan presensi", "attendance_records", "$2 IN (check_in_location_id, check_out_location_id)"},
	}}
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
		var used []string
		for _, u := range d.usages {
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
		if _, err := tx.Exec(ctx, `DELETE FROM `+d.table+` WHERE company_id=$1 AND id=$2`, companyID, id); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, &actorID, "org."+d.entity+".delete", d.entity, id.String(), map[string]any{"name": name})
	})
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
