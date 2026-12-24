// Package org: struktur organisasi (cabang, departemen, jabatan), shift, hari libur, lokasi presensi.
package org

import (
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
)

var (
	ErrNotFound = errors.New("data tidak ditemukan")
	ErrConflict = errors.New("data sudah ada")
)

// InputError membawa galat validasi per field.
type InputError struct{ Fields map[string]string }

func (e *InputError) Error() string { return "input tidak valid" }

type Branch struct {
	ID              uuid.UUID `json:"id"`
	Code            string    `json:"code"`
	Name            string    `json:"name"`
	Address         string    `json:"address,omitempty"`
	Timezone        string    `json:"timezone"`
	Latitude        *float64  `json:"latitude,omitempty"`
	Longitude       *float64  `json:"longitude,omitempty"`
	GeofenceRadiusM *int      `json:"geofence_radius_m,omitempty"`
	IsActive        bool      `json:"is_active"`
	CreatedAt       time.Time `json:"created_at"`
}

type BranchInput struct {
	Code            string   `json:"code"`
	Name            string   `json:"name"`
	Address         string   `json:"address"`
	Timezone        string   `json:"timezone"`
	Latitude        *float64 `json:"latitude"`
	Longitude       *float64 `json:"longitude"`
	GeofenceRadiusM *int     `json:"geofence_radius_m"`
	IsActive        *bool    `json:"is_active"` // hanya dibaca saat mengubah; kosong = tetap
}

type Department struct {
	ID       uuid.UUID  `json:"id"`
	ParentID *uuid.UUID `json:"parent_id"`
	Code     string     `json:"code"`
	Name     string     `json:"name"`
	IsActive bool       `json:"is_active"`
	// WorkAnywhere: seluruh karyawan departemen boleh presensi di luar geofence (WFH).
	WorkAnywhere bool      `json:"work_anywhere"`
	CreatedAt    time.Time `json:"created_at"`
}

type DepartmentInput struct {
	ParentID *uuid.UUID `json:"parent_id"`
	Code     string     `json:"code"`
	Name     string     `json:"name"`
	IsActive *bool      `json:"is_active"` // hanya dibaca saat mengubah; kosong = tetap
}

type Position struct {
	ID           uuid.UUID  `json:"id"`
	DepartmentID *uuid.UUID `json:"department_id"`
	ParentID     *uuid.UUID `json:"parent_id"` // jabatan atasan di departemen yang sama
	Code         string     `json:"code"`
	Name         string     `json:"name"`
	IsActive     bool       `json:"is_active"`
	CreatedAt    time.Time  `json:"created_at"`
}

type PositionInput struct {
	DepartmentID *uuid.UUID `json:"department_id"`
	ParentID     *uuid.UUID `json:"parent_id"`
	Code         string     `json:"code"`
	Name         string     `json:"name"`
	IsActive     *bool      `json:"is_active"` // hanya dibaca saat mengubah; kosong = tetap
}

type Shift struct {
	ID                   uuid.UUID `json:"id"`
	Name                 string    `json:"name"`
	StartTime            string    `json:"start_time"` // HH:MM
	EndTime              string    `json:"end_time"`   // HH:MM
	BreakMinutes         int       `json:"break_minutes"`
	LateToleranceMinutes int       `json:"late_tolerance_minutes"`
	CrossesMidnight      bool      `json:"crosses_midnight"`
	WorkDays             []int     `json:"work_days"` // ISO 1=Senin .. 7=Minggu
	IsActive             bool      `json:"is_active"`
	CreatedAt            time.Time `json:"created_at"`
}

type ShiftInput struct {
	Name                 string `json:"name"`
	StartTime            string `json:"start_time"`
	EndTime              string `json:"end_time"`
	BreakMinutes         int    `json:"break_minutes"`
	LateToleranceMinutes int    `json:"late_tolerance_minutes"`
	WorkDays             []int  `json:"work_days"` // kosong = Senin–Jumat
	IsActive             *bool  `json:"is_active"` // hanya dibaca saat mengubah; kosong = tetap
}

// DefaultWorkDays dipakai bila karyawan tanpa shift (Senin–Jumat).
var DefaultWorkDays = []int{1, 2, 3, 4, 5}

// IsWorkday: apakah tanggal d termasuk hari kerja (ISO 1=Senin..7=Minggu). days kosong = Senin–Jumat.
func IsWorkday(days []int, d time.Time) bool {
	if len(days) == 0 {
		days = DefaultWorkDays
	}
	iso := int(d.Weekday())
	if iso == 0 {
		iso = 7
	}
	return slices.Contains(days, iso)
}

// normalizeWorkDays memvalidasi, mengurutkan, dan membuang duplikat. Kosong = Senin–Jumat.
func normalizeWorkDays(days []int) ([]int, bool) {
	if len(days) == 0 {
		return slices.Clone(DefaultWorkDays), true
	}
	for _, d := range days {
		if d < 1 || d > 7 {
			return nil, false
		}
	}
	out := slices.Clone(days)
	slices.Sort(out)
	return slices.Compact(out), true
}

type Holiday struct {
	ID   uuid.UUID `json:"id"`
	Date string    `json:"date"`
	Name string    `json:"name"`
}

type HolidayInput struct {
	Date string `json:"date"`
	Name string `json:"name"`
}

type Location struct {
	ID        uuid.UUID  `json:"id"`
	BranchID  *uuid.UUID `json:"branch_id"`
	Name      string     `json:"name"`
	Latitude  float64    `json:"latitude"`
	Longitude float64    `json:"longitude"`
	RadiusM   int        `json:"radius_m"`
	IsActive  bool       `json:"is_active"`
	// AllowedIPs: HR-ATT-15, IP/CIDR jaringan kantor; kosong = tidak dicek.
	AllowedIPs []string  `json:"allowed_ips"`
	CreatedAt  time.Time `json:"created_at"`
}

type LocationInput struct {
	BranchID  *uuid.UUID `json:"branch_id"`
	Name      string     `json:"name"`
	Latitude  float64    `json:"latitude"`
	Longitude float64    `json:"longitude"`
	RadiusM   int        `json:"radius_m"`
	IsActive  *bool      `json:"is_active"` // hanya dibaca saat mengubah; kosong = tetap
}
