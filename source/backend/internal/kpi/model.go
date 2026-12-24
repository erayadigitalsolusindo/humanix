// Package kpi: indikator KPI dan penilaian kinerja karyawan per periode (HR-EMP-08).
package kpi

import (
	"errors"
	"slices"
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

// maxValue: batas target/realisasi, sesuai numeric(14,2).
const maxValue = 999_999_999_999

type InputError struct{ Fields map[string]string }

func (e *InputError) Error() string { return "input tidak valid" }

type Indicator struct {
	ID       uuid.UUID `json:"id"`
	Code     string    `json:"code"`
	Name     string    `json:"name"`
	Unit     string    `json:"unit"`
	Weight   int       `json:"weight"`
	IsActive bool      `json:"is_active"`
	// Target nil = skor 0–100 diisi manual; terisi = skor dihitung dari realisasi.
	Target         *float64   `json:"target"`
	Direction      string     `json:"direction"` // higher | lower
	Source         string     `json:"source"`    // manual | attendance | punctuality | tasks
	DepartmentID   *uuid.UUID `json:"department_id"`
	DepartmentName string     `json:"department_name"`
	PositionID     *uuid.UUID `json:"position_id"`
	PositionName   string     `json:"position_name"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

type IndicatorInput struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	Unit     string `json:"unit"`
	Weight   int    `json:"weight"`
	IsActive *bool  `json:"is_active"`

	Target       *float64   `json:"target"`
	Direction    string     `json:"direction"`
	Source       string     `json:"source"`
	DepartmentID *uuid.UUID `json:"department_id"`
	PositionID   *uuid.UUID `json:"position_id"`
}

// item: salinan definisi indikator untuk rincian penilaian.
func (x Indicator) item() EvaluationItem {
	return EvaluationItem{IndicatorID: &x.ID, IndicatorName: x.Name, Unit: x.Unit, Weight: x.Weight, Target: x.Target, Direction: x.Direction, Source: x.Source}
}

type EvaluationItem struct {
	ID            uuid.UUID  `json:"id"`
	IndicatorID   *uuid.UUID `json:"indicator_id"`
	IndicatorName string     `json:"indicator_name"`
	Unit          string     `json:"unit"`
	Weight        int        `json:"weight"`
	Target        *float64   `json:"target"`
	Actual        *float64   `json:"actual"`
	Direction     string     `json:"direction"`
	Source        string     `json:"source"`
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
	Score       int       `json:"score"`  // dipakai hanya bila indikator tanpa target
	Actual      *float64  `json:"actual"` // realisasi; diabaikan untuk indikator otomatis yang ada datanya
	Note        string    `json:"note"`
}

func normalizeIndicator(in *IndicatorInput) {
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	in.Unit = strings.TrimSpace(in.Unit)
	if in.Weight == 0 {
		in.Weight = 1
	}
	if in.Direction == "" {
		in.Direction = "higher"
	}
	if in.Source == "" {
		in.Source = "manual"
	}
	if in.Source != "manual" { // sumber otomatis selalu persentase, makin tinggi makin baik
		in.Unit, in.Direction = "%", "higher"
		if in.Target == nil {
			full := 100.0
			in.Target = &full
		}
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
	if in.Direction != "higher" && in.Direction != "lower" {
		e.Add("direction", "pilih higher atau lower")
	}
	if !slices.Contains([]string{"manual", "attendance", "punctuality", "tasks"}, in.Source) {
		e.Add("source", "sumber tidak dikenal")
	}
	if t := in.Target; t != nil {
		switch {
		case *t < 0 || *t > maxValue:
			e.Add("target", "di luar rentang")
		case in.Direction != "lower" && *t < 0.01:
			e.Add("target", "harus lebih dari 0")
		case in.Source != "manual" && *t > 100:
			e.Add("target", "maksimal 100%")
		}
	}
	return e
}
