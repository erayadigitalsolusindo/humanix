// Package org: struktur organisasi (cabang, departemen, jabatan), shift, hari libur, lokasi presensi.
package org

import (
	"errors"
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
}

type Department struct {
	ID        uuid.UUID  `json:"id"`
	ParentID  *uuid.UUID `json:"parent_id"`
	Code      string     `json:"code"`
	Name      string     `json:"name"`
	IsActive  bool       `json:"is_active"`
	CreatedAt time.Time  `json:"created_at"`
}

type DepartmentInput struct {
	ParentID *uuid.UUID `json:"parent_id"`
	Code     string     `json:"code"`
	Name     string     `json:"name"`
}

type Position struct {
	ID           uuid.UUID  `json:"id"`
	DepartmentID *uuid.UUID `json:"department_id"`
	Code         string     `json:"code"`
	Name         string     `json:"name"`
	IsActive     bool       `json:"is_active"`
	CreatedAt    time.Time  `json:"created_at"`
}

type PositionInput struct {
	DepartmentID *uuid.UUID `json:"department_id"`
	Code         string     `json:"code"`
	Name         string     `json:"name"`
}

type Shift struct {
	ID                   uuid.UUID `json:"id"`
	Name                 string    `json:"name"`
	StartTime            string    `json:"start_time"` // HH:MM
	EndTime              string    `json:"end_time"`   // HH:MM
	BreakMinutes         int       `json:"break_minutes"`
	LateToleranceMinutes int       `json:"late_tolerance_minutes"`
	CrossesMidnight      bool      `json:"crosses_midnight"`
	IsActive             bool      `json:"is_active"`
	CreatedAt            time.Time `json:"created_at"`
}

type ShiftInput struct {
	Name                 string `json:"name"`
	StartTime            string `json:"start_time"`
	EndTime              string `json:"end_time"`
	BreakMinutes         int    `json:"break_minutes"`
	LateToleranceMinutes int    `json:"late_tolerance_minutes"`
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
	CreatedAt time.Time  `json:"created_at"`
}

type LocationInput struct {
	BranchID  *uuid.UUID `json:"branch_id"`
	Name      string     `json:"name"`
	Latitude  float64    `json:"latitude"`
	Longitude float64    `json:"longitude"`
	RadiusM   int        `json:"radius_m"`
}
