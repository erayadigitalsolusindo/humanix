// Package kpi: indikator KPI dan penilaian kinerja karyawan per periode (HR-EMP-08).
package kpi

import (
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"eraya-hr/backend/internal/platform/validate"
)

var (
	ErrNotFound         = errors.New("indikator KPI tidak ditemukan")
	ErrConflict         = errors.New("kode indikator sudah dipakai")
	ErrInUse            = errors.New("indikator masih dipakai penilaian")
	ErrEvalNotFound     = errors.New("penilaian KPI tidak ditemukan")
	ErrEvalConflict     = errors.New("penilaian periode ini sudah ada")
	ErrEmployeeNotFound = errors.New("karyawan tidak ditemukan")
)

type InputError struct{ Fields map[string]string }

func (e *InputError) Error() string { return "input tidak valid" }

type Indicator struct {
	ID        uuid.UUID `json:"id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	Unit      string    `json:"unit"`
	Weight    int       `json:"weight"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type IndicatorInput struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	Unit     string `json:"unit"`
	Weight   int    `json:"weight"`
	IsActive *bool  `json:"is_active"`
}

type EvaluationItem struct {
	ID            uuid.UUID  `json:"id"`
	IndicatorID   *uuid.UUID `json:"indicator_id"`
	IndicatorName string     `json:"indicator_name"`
	Weight        int        `json:"weight"`
	Score         int        `json:"score"`
	Note          string     `json:"note"`
}

type Evaluation struct {
	ID           uuid.UUID        `json:"id"`
	EmployeeID   uuid.UUID        `json:"employee_id"`
	EmployeeName string           `json:"employee_name"`
	EmployeeNo   string           `json:"employee_no"`
	Period       string           `json:"period"`
	TotalScore   float64          `json:"total_score"`
	Grade        string           `json:"grade"`
	Note         string           `json:"note"`
	Items        []EvaluationItem `json:"items,omitempty"`
	CreatedAt    time.Time        `json:"created_at"`
	UpdatedAt    time.Time        `json:"updated_at"`
}

type EvaluationInput struct {
	EmployeeID *uuid.UUID            `json:"employee_id"`
	Period     string                `json:"period"`
	Note       string                `json:"note"`
	Items      []EvaluationItemInput `json:"items"`
}

type EvaluationItemInput struct {
	IndicatorID uuid.UUID `json:"indicator_id"`
	Score       int       `json:"score"`
	Note        string    `json:"note"`
}

func normalizeIndicator(in *IndicatorInput) {
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	in.Unit = strings.TrimSpace(in.Unit)
	if in.Weight == 0 {
		in.Weight = 1
	}
}

func validateIndicator(in IndicatorInput) validate.Errors {
	e := validate.Errors{}
	validate.Required(e, "code", in.Code)
	validate.MaxLen(e, "code", in.Code, 30)
	if in.Code != "" && strings.ContainsAny(in.Code, " \t\n") {
		e.Add("code", "tidak boleh berisi spasi")
	}
	validate.Required(e, "name", in.Name)
	validate.MaxLen(e, "name", in.Name, 100)
	validate.MaxLen(e, "unit", in.Unit, 20)
	if in.Weight < 1 || in.Weight > 100 {
		e.Add("weight", "pilih 1–100")
	}
	return e
}
