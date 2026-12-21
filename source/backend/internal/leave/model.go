// Package leave: jenis cuti, saldo, pengajuan cuti/izin, dan persetujuan.
package leave

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrNotFound          = errors.New("data tidak ditemukan")
	ErrConflict          = errors.New("data sudah ada")
	ErrInsufficientQuota = errors.New("saldo cuti tidak cukup")
	ErrOverlap           = errors.New("tanggal bentrok dengan pengajuan lain")
	ErrNotPending        = errors.New("pengajuan sudah diproses")
	ErrTypeNotFound      = errors.New("jenis cuti tidak ditemukan")
)

type InputError struct{ Fields map[string]string }

func (e *InputError) Error() string { return "input tidak valid" }

type LeaveType struct {
	ID                 uuid.UUID `json:"id"`
	Code               string    `json:"code"`
	Name               string    `json:"name"`
	AnnualQuotaDays    float64   `json:"annual_quota_days"`
	RequiresAttachment bool      `json:"requires_attachment"`
	IsActive           bool      `json:"is_active"`
	// Carry-over sisa cuti ke tahun berikutnya: maks hari dibawa (0 = tidak dibawa) dan masa berlaku bulan (0 = s.d. akhir tahun).
	CarryOverMaxDays      float64 `json:"carry_over_max_days"`
	CarryOverExpiryMonths int     `json:"carry_over_expiry_months"`
}

type LeaveTypeInput struct {
	Code               string  `json:"code"`
	Name               string  `json:"name"`
	AnnualQuotaDays    float64 `json:"annual_quota_days"`
	RequiresAttachment bool    `json:"requires_attachment"`
	CarryOverRule
}

type Balance struct {
	LeaveTypeID     uuid.UUID `json:"leave_type_id"`
	Code            string    `json:"code"`
	Name            string    `json:"name"`
	Year            int       `json:"year"`
	EntitlementDays float64   `json:"entitlement_days"`
	// AdjustmentDays: penyesuaian manual HR; CarryOverDays: sisa tahun lalu yang masih berlaku (0 setelah hangus kecuali sudah terpakai).
	AdjustmentDays     float64 `json:"adjustment_days"`
	CarryOverDays      float64 `json:"carry_over_days"`
	CarryOverExpiresOn *string `json:"carry_over_expires_on"`
	UsedDays           float64 `json:"used_days"`
	RemainingDays      float64 `json:"remaining_days"`
}

type Request struct {
	ID            uuid.UUID `json:"id"`
	EmployeeID    uuid.UUID `json:"employee_id"`
	EmployeeName  string    `json:"employee_name,omitempty"`
	LeaveTypeID   uuid.UUID `json:"leave_type_id"`
	LeaveTypeName string    `json:"leave_type_name,omitempty"`
	StartDate     string    `json:"start_date"`
	EndDate       string    `json:"end_date"`
	Days          int       `json:"days"`
	Reason        string    `json:"reason"`
	Status        string    `json:"status"`
	ReviewNote    string    `json:"review_note,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

type RequestInput struct {
	EmployeeID  *uuid.UUID `json:"employee_id"`
	LeaveTypeID uuid.UUID  `json:"leave_type_id"`
	StartDate   string     `json:"start_date"`
	EndDate     string     `json:"end_date"`
	Reason      string     `json:"reason"`
}
