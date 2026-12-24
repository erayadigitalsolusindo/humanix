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
	ErrOnBreak           = errors.New("sedang istirahat")
	ErrNoBreak           = errors.New("tidak sedang istirahat")
	ErrNoSelfie          = errors.New("selfie wajib diisi")
	ErrTrackingActive    = errors.New("sesi live tracking masih aktif")
	ErrNoTrackingSession = errors.New("tidak ada sesi live tracking aktif")
	ErrVisitOpen         = errors.New("masih ada kunjungan yang terbuka")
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
	// CapturedAt diisi aplikasi untuk presensi yang direkam saat offline lalu dikirim belakangan.
	CapturedAt *time.Time `json:"captured_at"`
	// FaceEmbedding: embedding SFace 128 dimensi dari wajah yang lolos liveness di HP (wajib bila sudah daftar wajah).
	FaceEmbedding []float32 `json:"face_embedding"`
	// IsMocked: aplikasi mendeteksi lokasi palsu (mock location / fake GPS) → ditolak.
	IsMocked bool `json:"is_mocked"`
	// ClientIP diisi handler dari RemoteAddr (setelah RealIP), bukan dari body (HR-ATT-15).
	ClientIP string `json:"-"`
}

// IPError: IP pengirim tidak ada di daftar jaringan lokasi presensi (HR-ATT-15).
type IPError struct{ LocationName string }

func (e *IPError) Error() string {
	return "Presensi di " + e.LocationName + " harus memakai jaringan (Wi-Fi) kantor."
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
	// WFH: masuk di luar radius lokasi yang diterima karena izin bebas lokasi.
	WFH bool `json:"wfh"`
	// Skor kemiripan wajah (cosine SFace) saat masuk/pulang; null = tanpa verifikasi wajah.
	CheckInFaceScore  *float64 `json:"check_in_face_score"`
	CheckOutFaceScore *float64 `json:"check_out_face_score"`
	// CheckOutAuto: jam pulang diisi otomatis oleh worker (karyawan lupa absen pulang).
	CheckOutAuto bool `json:"check_out_auto"`
}

type TodayInfo struct {
	Date   string     `json:"date"`
	Shift  *ShiftInfo `json:"shift,omitempty"`
	Record *Record    `json:"record,omitempty"`
	// WorkAnywhere: boleh presensi di luar radius lokasi (izin tetap, atau pengajuan WFH/WFA yang disetujui hari ini).
	WorkAnywhere bool `json:"work_anywhere"`
	// FaceRequired: perusahaan mewajibkan verifikasi wajah.
	FaceRequired bool       `json:"face_required"`
	Breaks       []Break    `json:"breaks"`
	Locations    []Location `json:"locations"`
}

// BreakReasons: alasan istirahat yang diizinkan (sama dengan CHECK di migrasi 0017).
var BreakReasons = []string{"ibadah", "makan", "pribadi", "lainnya"}

type BreakInput struct {
	Reason string `json:"reason"`
	Note   string `json:"note"`
}

type Break struct {
	ID        uuid.UUID  `json:"id"`
	Date      string     `json:"date"`
	Reason    string     `json:"reason"`
	Note      string     `json:"note,omitempty"`
	StartedAt time.Time  `json:"started_at"`
	EndedAt   *time.Time `json:"ended_at,omitempty"`
}

type ShiftInfo struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	StartTime string    `json:"start_time"`
	EndTime   string    `json:"end_time"`
	// WorkDays: hari kerja ISO (1=Senin..7=Minggu), dipakai mobile untuk menjadwalkan pengingat presensi.
	WorkDays []int `json:"work_days"`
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
	HasAttach    bool       `json:"has_attachment"`
	Attachment   string     `json:"attachment,omitempty"` // hanya di detail milik sendiri
	CreatedAt    time.Time  `json:"created_at"`
}

type CorrectionInput struct {
	EmployeeID uuid.UUID  `json:"employee_id"`
	Date       string     `json:"date"`
	CheckInAt  *time.Time `json:"check_in_at"`
	CheckOutAt *time.Time `json:"check_out_at"`
	Reason     string     `json:"reason"`
	Attachment string     `json:"attachment"`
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
