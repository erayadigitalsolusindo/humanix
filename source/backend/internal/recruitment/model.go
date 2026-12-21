// Package recruitment: lowongan, pelamar, tahapan seleksi, dan penerimaan pelamar menjadi karyawan (HR-EMP-07).
package recruitment

import (
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"eraya-hr/backend/internal/platform/validate"
)

var (
	ErrNotFound          = errors.New("lowongan tidak ditemukan")
	ErrApplicantNotFound = errors.New("pelamar tidak ditemukan")
	ErrConflict          = errors.New("email pelamar atau nomor karyawan sudah dipakai")
	ErrInUse             = errors.New("lowongan masih punya pelamar")
	ErrClosed            = errors.New("lowongan tidak menerima pelamar baru")
	ErrHired             = errors.New("pelamar sudah menjadi karyawan")
)

type InputError struct{ Fields map[string]string }

func (e *InputError) Error() string { return "input tidak valid" }

var vacancyStatuses = map[string]bool{"draft": true, "open": true, "closed": true}
var employmentStatuses = map[string]bool{"permanent": true, "contract": true, "intern": true, "daily": true}

// applicantStages: tahap yang boleh diisi langsung. "hired" hanya lewat endpoint hire.
var applicantStages = map[string]bool{"screening": true, "interview": true, "test": true, "offered": true, "rejected": true}

type Vacancy struct {
	ID               uuid.UUID  `json:"id"`
	Title            string     `json:"title"`
	DepartmentID     *uuid.UUID `json:"department_id"`
	DepartmentName   string     `json:"department_name,omitempty"`
	PositionID       *uuid.UUID `json:"position_id"`
	PositionName     string     `json:"position_name,omitempty"`
	EmploymentStatus string     `json:"employment_status"`
	Description      string     `json:"description"`
	Headcount        int        `json:"headcount"`
	Status           string     `json:"status"`
	OpenedAt         string     `json:"opened_at"`
	ClosedAt         *string    `json:"closed_at"`
	ApplicantCount   int        `json:"applicant_count"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

type VacancyInput struct {
	Title            string     `json:"title"`
	DepartmentID     *uuid.UUID `json:"department_id"`
	PositionID       *uuid.UUID `json:"position_id"`
	EmploymentStatus string     `json:"employment_status"`
	Description      string     `json:"description"`
	Headcount        int        `json:"headcount"`
	Status           string     `json:"status"`
	OpenedAt         string     `json:"opened_at"`
	ClosedAt         string     `json:"closed_at"`
}

type Applicant struct {
	ID           uuid.UUID  `json:"id"`
	VacancyID    uuid.UUID  `json:"vacancy_id"`
	VacancyTitle string     `json:"vacancy_title,omitempty"`
	Name         string     `json:"name"`
	Email        string     `json:"email"`
	Phone        string     `json:"phone"`
	Source       string     `json:"source"`
	Stage        string     `json:"stage"`
	AppliedAt    string     `json:"applied_at"`
	Note         string     `json:"note"`
	EmployeeID   *uuid.UUID `json:"employee_id"`
	EmployeeNo   string     `json:"employee_no,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

type ApplicantInput struct {
	VacancyID *uuid.UUID `json:"vacancy_id"`
	Name      string     `json:"name"`
	Email     string     `json:"email"`
	Phone     string     `json:"phone"`
	Source    string     `json:"source"`
	Stage     string     `json:"stage"`
	AppliedAt string     `json:"applied_at"`
	Note      string     `json:"note"`
}

// HireInput: data kepegawaian saat pelamar diterima. Departemen/jabatan kosong memakai data lowongan.
type HireInput struct {
	EmployeeNo       string     `json:"employee_no"`
	JoinDate         string     `json:"join_date"`
	EmploymentStatus string     `json:"employment_status"`
	BranchID         *uuid.UUID `json:"branch_id"`
	DepartmentID     *uuid.UUID `json:"department_id"`
	PositionID       *uuid.UUID `json:"position_id"`
	ShiftID          *uuid.UUID `json:"shift_id"`
	SupervisorID     *uuid.UUID `json:"supervisor_id"`
}

func validDate(s string) bool {
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

func normalizeVacancy(in *VacancyInput, today string) {
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	in.EmploymentStatus = strings.ToLower(strings.TrimSpace(in.EmploymentStatus))
	in.Status = strings.ToLower(strings.TrimSpace(in.Status))
	in.OpenedAt = strings.TrimSpace(in.OpenedAt)
	in.ClosedAt = strings.TrimSpace(in.ClosedAt)
	if in.EmploymentStatus == "" {
		in.EmploymentStatus = "permanent"
	}
	if in.Status == "" {
		in.Status = "open"
	}
	if in.OpenedAt == "" {
		in.OpenedAt = today
	}
	if in.Headcount == 0 {
		in.Headcount = 1
	}
	if in.Status != "closed" {
		in.ClosedAt = ""
	} else if in.ClosedAt == "" {
		in.ClosedAt = today
	}
}

func validateVacancy(in VacancyInput) validate.Errors {
	e := validate.Errors{}
	validate.Required(e, "title", in.Title)
	validate.MaxLen(e, "title", in.Title, 150)
	validate.MaxLen(e, "description", in.Description, 2000)
	if !employmentStatuses[in.EmploymentStatus] {
		e.Add("employment_status", "pilih permanent|contract|intern|daily")
	}
	if !vacancyStatuses[in.Status] {
		e.Add("status", "pilih draft|open|closed")
	}
	if in.Headcount < 1 || in.Headcount > 100 {
		e.Add("headcount", "pilih 1–100")
	}
	if !validDate(in.OpenedAt) {
		e.Add("opened_at", "format YYYY-MM-DD")
	}
	if in.ClosedAt != "" && !validDate(in.ClosedAt) {
		e.Add("closed_at", "format YYYY-MM-DD")
	}
	if validDate(in.OpenedAt) && validDate(in.ClosedAt) && in.ClosedAt < in.OpenedAt {
		e.Add("closed_at", "tidak boleh sebelum opened_at")
	}
	return e
}

func normalizeApplicant(in *ApplicantInput, today string) {
	in.Name = strings.TrimSpace(in.Name)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.Phone = strings.TrimSpace(in.Phone)
	in.Source = strings.TrimSpace(in.Source)
	in.Stage = strings.ToLower(strings.TrimSpace(in.Stage))
	in.AppliedAt = strings.TrimSpace(in.AppliedAt)
	in.Note = strings.TrimSpace(in.Note)
	if in.Stage == "" {
		in.Stage = "screening"
	}
	if in.AppliedAt == "" {
		in.AppliedAt = today
	}
}

func validateApplicant(in ApplicantInput) validate.Errors {
	e := validate.Errors{}
	if in.VacancyID == nil || *in.VacancyID == uuid.Nil {
		e.Add("vacancy_id", "wajib diisi")
	}
	validate.Required(e, "name", in.Name)
	validate.MaxLen(e, "name", in.Name, 150)
	if in.Email != "" && !validate.Email(in.Email) {
		e.Add("email", "format email tidak valid")
	}
	validate.MaxLen(e, "email", in.Email, 150)
	validate.MaxLen(e, "phone", in.Phone, 40)
	validate.MaxLen(e, "source", in.Source, 60)
	validate.MaxLen(e, "note", in.Note, 500)
	if in.Stage == "hired" {
		e.Add("stage", "gunakan tombol Terima agar pelamar dibuat sebagai karyawan")
	} else if !applicantStages[in.Stage] {
		e.Add("stage", "pilih screening|interview|test|offered|rejected")
	}
	if !validDate(in.AppliedAt) {
		e.Add("applied_at", "format YYYY-MM-DD")
	}
	return e
}
