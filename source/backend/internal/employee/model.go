// Package employee: master karyawan, kontrak, impor CSV, dan penautan akun ESS.
package employee

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrNotFound  = errors.New("karyawan tidak ditemukan")
	ErrConflict  = errors.New("data karyawan sudah ada")
	ErrNotLinked = errors.New("akun belum tertaut ke data karyawan")
	ErrInactive  = errors.New("karyawan nonaktif")
)

type InputError struct{ Fields map[string]string }

func (e *InputError) Error() string { return "input tidak valid" }

type Employee struct {
	ID                  uuid.UUID `json:"id"`
	EmployeeNo          string    `json:"employee_no"`
	NIK                 string    `json:"nik,omitempty"`
	Name                string    `json:"name"`
	Email               string    `json:"email,omitempty"`
	Phone               string    `json:"phone,omitempty"`
	Address             string    `json:"address,omitempty"`
	BirthPlace          string    `json:"birth_place,omitempty"`
	BirthDate           *string   `json:"birth_date,omitempty"`
	Gender              string    `json:"gender,omitempty"`
	MaritalStatus       string    `json:"marital_status,omitempty"`
	PTKPStatus          string    `json:"ptkp_status,omitempty"`
	NPWP                string    `json:"npwp,omitempty"`
	BPJSKesehatan       string    `json:"bpjs_kesehatan,omitempty"`
	BPJSKetenagakerjaan string    `json:"bpjs_ketenagakerjaan,omitempty"`
	BankName            string    `json:"bank_name,omitempty"`
	BankAccountNo       string    `json:"bank_account_no,omitempty"`
	BankAccountName     string    `json:"bank_account_name,omitempty"`
	// Status pajak (HR-PR-05): non_resident = PPh 26 dengan tarif pph26_rate; pph21_dtp = PPh 21 ditanggung pemerintah.
	TaxResidency     string     `json:"tax_residency"`
	PPh26Rate        float64    `json:"pph26_rate"`
	PPh21DTP         bool       `json:"pph21_dtp"`
	BranchID         *uuid.UUID `json:"branch_id"`
	DepartmentID     *uuid.UUID `json:"department_id"`
	PositionID       *uuid.UUID `json:"position_id"`
	ShiftID          *uuid.UUID `json:"shift_id"`
	SupervisorID     *uuid.UUID `json:"supervisor_id"`
	DepartmentName   string     `json:"department_name,omitempty"`
	PositionName     string     `json:"position_name,omitempty"`
	BranchName       string     `json:"branch_name,omitempty"`
	ShiftName        string     `json:"shift_name,omitempty"`
	EmploymentStatus string     `json:"employment_status"`
	JoinDate         string     `json:"join_date"`
	EndDate          *string    `json:"end_date,omitempty"`
	Status           string     `json:"status"`
	AccountID        *uuid.UUID `json:"account_id"`
	WorkAnywhere     bool       `json:"work_anywhere"`
	DeviceBoundAt    *time.Time `json:"device_bound_at"`
	CreatedAt        time.Time  `json:"created_at"`
}

type EmployeeInput struct {
	EmployeeNo          string     `json:"employee_no"`
	NIK                 string     `json:"nik"`
	Name                string     `json:"name"`
	Email               string     `json:"email"`
	Phone               string     `json:"phone"`
	Address             string     `json:"address"`
	BirthPlace          string     `json:"birth_place"`
	BirthDate           string     `json:"birth_date"`
	Gender              string     `json:"gender"`
	MaritalStatus       string     `json:"marital_status"`
	PTKPStatus          string     `json:"ptkp_status"`
	NPWP                string     `json:"npwp"`
	BPJSKesehatan       string     `json:"bpjs_kesehatan"`
	BPJSKetenagakerjaan string     `json:"bpjs_ketenagakerjaan"`
	BankName            string     `json:"bank_name"`
	BankAccountNo       string     `json:"bank_account_no"`
	BankAccountName     string     `json:"bank_account_name"`
	BranchID            *uuid.UUID `json:"branch_id"`
	DepartmentID        *uuid.UUID `json:"department_id"`
	PositionID          *uuid.UUID `json:"position_id"`
	ShiftID             *uuid.UUID `json:"shift_id"`
	SupervisorID        *uuid.UUID `json:"supervisor_id"`
	EmploymentStatus    string     `json:"employment_status"`
	JoinDate            string     `json:"join_date"`
	EndDate             string     `json:"end_date"`
	Status              string     `json:"status"`
}

// BankInput: rekening bank karyawan untuk ekspor transfer gaji.
type TaxInput struct {
	TaxResidency string  `json:"tax_residency"`
	PPh26Rate    float64 `json:"pph26_rate"`
	PPh21DTP     bool    `json:"pph21_dtp"`
}

// ContactInput: data yang boleh diubah karyawan sendiri. Email tidak termasuk karena dipakai menautkan akun login.
type ContactInput struct {
	Phone   string `json:"phone"`
	Address string `json:"address"`
}

type BankInput struct {
	BankName        string `json:"bank_name"`
	BankAccountNo   string `json:"bank_account_no"`
	BankAccountName string `json:"bank_account_name"`
}

type Contract struct {
	ID           uuid.UUID `json:"id"`
	EmployeeID   uuid.UUID `json:"employee_id"`
	ContractNo   string    `json:"contract_no"`
	ContractType string    `json:"contract_type"`
	StartDate    string    `json:"start_date"`
	EndDate      *string   `json:"end_date"`
	Notes        string    `json:"notes,omitempty"`
	// HasAttachment: ada lampiran PDF kontrak (isi lewat endpoint .../attachment).
	HasAttachment bool      `json:"has_attachment"`
	CreatedAt     time.Time `json:"created_at"`
}

type ContractInput struct {
	ContractNo   string `json:"contract_no"`
	ContractType string `json:"contract_type"`
	StartDate    string `json:"start_date"`
	EndDate      string `json:"end_date"`
	Notes        string `json:"notes"`
	// Attachment: PDF kontrak sebagai data URL (data:application/pdf;base64,...), opsional.
	Attachment string `json:"attachment"`
}

// ExpiringContract: kontrak terakhir karyawan aktif yang berakhir dalam rentang pengingat.
type ExpiringContract struct {
	Contract
	EmployeeName string `json:"employee_name"`
	EmployeeNo   string `json:"employee_no"`
	DaysLeft     int    `json:"days_left"`
}

type ListFilter struct {
	Search       string
	DepartmentID *uuid.UUID
	Status       string
	Page         int
	Limit        int
}

type ListResult struct {
	Items []Employee `json:"items"`
	Total int        `json:"total"`
	Page  int        `json:"page"`
	Limit int        `json:"limit"`
}

// EmployeeRef ringkasan karyawan untuk modul absensi/cuti/tracker.
type EmployeeRef struct {
	ID           uuid.UUID
	Name         string
	Email        string
	DepartmentID *uuid.UUID
	ShiftID      *uuid.UUID
	// WorkAnywhere: karyawan atau departemennya boleh presensi di luar geofence (WFH).
	WorkAnywhere bool
}

type ImportReport struct {
	Total    int        `json:"total"`
	Valid    int        `json:"valid"`
	Imported int        `json:"imported"`
	Errors   []RowError `json:"errors"`
}

type RowError struct {
	Row    int      `json:"row"`
	Fields []string `json:"fields"`
}
