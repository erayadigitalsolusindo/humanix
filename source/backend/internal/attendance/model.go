// Package attendance: presensi mobile (GPS + selfie + geofence), rekap, koreksi, time tracker.
package attendance

import (
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

var (
	ErrOutsideGeofence   = errors.New("di luar radius lokasi presensi")
	ErrAlreadyCheckedIn  = errors.New("sudah presensi masuk hari ini")
	ErrAlreadyCheckedOut = errors.New("sudah presensi pulang hari ini")
	ErrNotCheckedIn      = errors.New("belum presensi masuk")
	ErrNotFound          = errors.New("data tidak ditemukan")
	ErrConflict          = errors.New("data sudah ada")
	ErrInvalidState      = errors.New("status data tidak mengizinkan aksi ini")
	ErrNoSelfie          = errors.New("selfie wajib diisi")
)

type InputError struct{ Fields map[string]string }

func (e *InputError) Error() string { return "input tidak valid" }

// GeofenceError membawa detail jarak untuk respons galat.
type GeofenceError struct {
	LocationName string
	DistanceM    float64
	RadiusM      int
}

func (e *GeofenceError) Error() string {
	return fmt.Sprintf("lokasi Anda %.0f m dari %s (maksimal %d m)", e.DistanceM, e.LocationName, e.RadiusM)
}

type PunchInput struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	AccuracyM float64 `json:"accuracy_m"`
	Selfie    string  `json:"selfie"`
	Note      string  `json:"note"`
}

type Record struct {
	ID                uuid.UUID  `json:"id"`
	EmployeeID        uuid.UUID  `json:"employee_id"`
	EmployeeName      string     `json:"employee_name,omitempty"`
	DepartmentName    string     `json:"department_name,omitempty"`
	Date              string     `json:"date"`
	ShiftID           *uuid.UUID `json:"shift_id,omitempty"`
	ShiftName         string     `json:"shift_name,omitempty"`
	CheckInAt         *time.Time `json:"check_in_at,omitempty"`
	CheckInLat        *float64   `json:"check_in_lat,omitempty"`
	CheckInLng        *float64   `json:"check_in_lng,omitempty"`
	CheckInStatus     *string    `json:"check_in_status,omitempty"`
	LateMinutes       int        `json:"late_minutes"`
	CheckOutAt        *time.Time `json:"check_out_at,omitempty"`
	CheckOutStatus    *string    `json:"check_out_status,omitempty"`
	EarlyLeaveMinutes int        `json:"early_leave_minutes"`
	WorkMinutes       int        `json:"work_minutes"`
	LocationName      string     `json:"location_name,omitempty"`
	Source            string     `json:"source"`
	Note              string     `json:"note,omitempty"`
}

type TodayInfo struct {
	Date      string     `json:"date"`
	Shift     *ShiftInfo `json:"shift,omitempty"`
	Record    *Record    `json:"record,omitempty"`
	Locations []Location `json:"locations"`
}

type ShiftInfo struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	StartTime string    `json:"start_time"`
	EndTime   string    `json:"end_time"`
}

type Location struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Latitude  float64   `json:"latitude"`
	Longitude float64   `json:"longitude"`
	RadiusM   int       `json:"radius_m"`
}

type Correction struct {
	ID           uuid.UUID  `json:"id"`
	EmployeeID   uuid.UUID  `json:"employee_id"`
	EmployeeName string     `json:"employee_name,omitempty"`
	Date         string     `json:"date"`
	CheckInAt    *time.Time `json:"check_in_at,omitempty"`
	CheckOutAt   *time.Time `json:"check_out_at,omitempty"`
	Reason       string     `json:"reason"`
	Status       string     `json:"status"`
	ReviewNote   string     `json:"review_note,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
}

type CorrectionInput struct {
	EmployeeID uuid.UUID  `json:"employee_id"`
	Date       string     `json:"date"`
	CheckInAt  *time.Time `json:"check_in_at"`
	CheckOutAt *time.Time `json:"check_out_at"`
	Reason     string     `json:"reason"`
}

type Summary struct {
	Date            string `json:"date"`
	ActiveEmployees int    `json:"active_employees"`
	Present         int    `json:"present"`
	Late            int    `json:"late"`
	CheckedOut      int    `json:"checked_out"`
	NotPresent      int    `json:"not_present"`
}

type TimeEntry struct {
	ID           uuid.UUID  `json:"id"`
	EmployeeID   uuid.UUID  `json:"employee_id"`
	EmployeeName string     `json:"employee_name,omitempty"`
	Task         string     `json:"task"`
	Note         string     `json:"note,omitempty"`
	TaskID       *uuid.UUID `json:"task_id,omitempty"`
	ClientID     *uuid.UUID `json:"client_id,omitempty"`
	StartedAt    time.Time  `json:"started_at"`
	EndedAt      *time.Time `json:"ended_at,omitempty"`
	Minutes      *int       `json:"minutes,omitempty"`
}
