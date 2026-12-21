// Package asset: inventaris aset perusahaan yang dipegang karyawan (HR-EMP-09).
package asset

import (
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"eraya-hr/backend/internal/platform/validate"
)

var (
	ErrNotFound         = errors.New("aset tidak ditemukan")
	ErrConflict         = errors.New("kode aset sudah dipakai")
	ErrAssigned         = errors.New("aset masih dipegang karyawan")
	ErrNotAssigned      = errors.New("aset tidak sedang dipegang karyawan")
	ErrEmployeeNotFound = errors.New("karyawan tidak ditemukan")
)

type InputError struct{ Fields map[string]string }

func (e *InputError) Error() string { return "input tidak valid" }

var categories = map[string]bool{"laptop": true, "kendaraan": true, "elektronik": true, "perlengkapan": true, "lainnya": true}
var conditions = map[string]bool{"good": true, "fair": true, "damaged": true}

type Asset struct {
	ID            uuid.UUID  `json:"id"`
	Code          string     `json:"code"`
	Name          string     `json:"name"`
	Category      string     `json:"category"`
	SerialNo      *string    `json:"serial_no"`
	PurchaseDate  *string    `json:"purchase_date"`
	PurchasePrice int64      `json:"purchase_price"`
	Condition     string     `json:"condition"`
	Notes         string     `json:"notes"`
	EmployeeID    *uuid.UUID `json:"employee_id"`
	EmployeeName  *string    `json:"employee_name"`
	AssignedAt    *time.Time `json:"assigned_at"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

type Input struct {
	Code          string `json:"code"`
	Name          string `json:"name"`
	Category      string `json:"category"`
	SerialNo      string `json:"serial_no"`
	PurchaseDate  string `json:"purchase_date"`
	PurchasePrice int64  `json:"purchase_price"`
	Condition     string `json:"condition"`
	Notes         string `json:"notes"`
}

type AssignInput struct {
	EmployeeID *uuid.UUID `json:"employee_id"`
	Note       string     `json:"note"`
}

type Assignment struct {
	ID           uuid.UUID  `json:"id"`
	AssetID      uuid.UUID  `json:"asset_id"`
	AssetCode    string     `json:"asset_code"`
	AssetName    string     `json:"asset_name"`
	EmployeeID   uuid.UUID  `json:"employee_id"`
	EmployeeName string     `json:"employee_name"`
	AssignedAt   time.Time  `json:"assigned_at"`
	ReturnedAt   *time.Time `json:"returned_at"`
	Note         string     `json:"note"`
}

func normalize(in *Input) {
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	in.Category = strings.ToLower(strings.TrimSpace(in.Category))
	in.SerialNo = strings.TrimSpace(in.SerialNo)
	in.PurchaseDate = strings.TrimSpace(in.PurchaseDate)
	in.Condition = strings.ToLower(strings.TrimSpace(in.Condition))
	in.Notes = strings.TrimSpace(in.Notes)
	if in.Category == "" {
		in.Category = "lainnya"
	}
	if in.Condition == "" {
		in.Condition = "good"
	}
}

func (in *Input) validate() validate.Errors {
	e := validate.Errors{}
	validate.Required(e, "code", in.Code)
	validate.MaxLen(e, "code", in.Code, 40)
	if in.Code != "" && len([]rune(in.Code)) <= 40 {
		if strings.ContainsAny(in.Code, " \t\n") {
			e.Add("code", "tidak boleh berisi spasi")
		}
	}
	validate.Required(e, "name", in.Name)
	validate.MaxLen(e, "name", in.Name, 120)
	if !categories[in.Category] {
		e.Add("category", "pilih laptop|kendaraan|elektronik|perlengkapan|lainnya")
	}
	if !conditions[in.Condition] {
		e.Add("condition", "pilih good|fair|damaged")
	}
	if in.PurchaseDate != "" {
		if _, err := time.Parse("2006-01-02", in.PurchaseDate); err != nil {
			e.Add("purchase_date", "format YYYY-MM-DD")
		}
	}
	if in.PurchasePrice < 0 {
		e.Add("purchase_price", "tidak boleh negatif")
	}
	validate.MaxLen(e, "serial_no", in.SerialNo, 100)
	validate.MaxLen(e, "notes", in.Notes, 500)
	return e
}
