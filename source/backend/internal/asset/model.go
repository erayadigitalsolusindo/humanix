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
	ErrUnavailable      = errors.New("status aset bukan aktif")
)

type InputError struct{ Fields map[string]string }

func (e *InputError) Error() string { return "input tidak valid" }

var categories = map[string]bool{"laptop": true, "kendaraan": true, "elektronik": true, "perlengkapan": true, "lainnya": true}
var conditions = map[string]bool{"good": true, "fair": true, "damaged": true}
var statuses = map[string]bool{"active": true, "repair": true, "lost": true, "disposed": true}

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

	Status           string  `json:"status"` // active | repair | lost | disposed
	Location         string  `json:"location"`
	Department       string  `json:"department"` // departemen pemegang
	WarrantyUntil    *string `json:"warranty_until"`
	UsefulLifeMonths int     `json:"useful_life_months"` // 0 = tidak disusutkan
	BookValue        int64   `json:"book_value"`
	MaintenanceCost  int64   `json:"maintenance_cost"`
	NextServiceDate  *string `json:"next_service_date"` // dari catatan perawatan terakhir
}

// bookValue: nilai buku garis lurus tanpa nilai sisa; bulan berjalan dihitung penuh setelah tanggal beli terlewati.
func bookValue(price int64, purchased *string, lifeMonths int, now time.Time) int64 {
	if lifeMonths <= 0 || purchased == nil {
		return price
	}
	d, err := time.Parse(time.DateOnly, *purchased)
	if err != nil {
		return price
	}
	months := (now.Year()-d.Year())*12 + int(now.Month()-d.Month())
	if now.Day() < d.Day() {
		months--
	}
	months = min(max(months, 0), lifeMonths)
	return price - price*int64(months)/int64(lifeMonths)
}

// Maintenance: satu catatan servis/perawatan aset.
type Maintenance struct {
	ID              uuid.UUID `json:"id"`
	ServiceDate     string    `json:"service_date"`
	Description     string    `json:"description"`
	Vendor          string    `json:"vendor"`
	Cost            int64     `json:"cost"`
	NextServiceDate *string   `json:"next_service_date"`
}

type MaintenanceInput struct {
	ServiceDate     string `json:"service_date"`
	Description     string `json:"description"`
	Vendor          string `json:"vendor"`
	Cost            int64  `json:"cost"`
	NextServiceDate string `json:"next_service_date"`
}

func (in *MaintenanceInput) validate() validate.Errors {
	in.Description, in.Vendor = strings.TrimSpace(in.Description), strings.TrimSpace(in.Vendor)
	in.ServiceDate, in.NextServiceDate = strings.TrimSpace(in.ServiceDate), strings.TrimSpace(in.NextServiceDate)
	e := validate.Errors{}
	validate.Required(e, "description", in.Description)
	validate.MaxLen(e, "description", in.Description, 300)
	validate.MaxLen(e, "vendor", in.Vendor, 120)
	validate.Required(e, "service_date", in.ServiceDate)
	checkDate(e, "service_date", in.ServiceDate)
	checkDate(e, "next_service_date", in.NextServiceDate)
	if in.NextServiceDate != "" && in.NextServiceDate <= in.ServiceDate {
		e.Add("next_service_date", "harus setelah tanggal servis")
	}
	if in.Cost < 0 {
		e.Add("cost", "tidak boleh negatif")
	}
	return e
}

func checkDate(e validate.Errors, field, v string) {
	if v == "" {
		return
	}
	if _, err := time.Parse(time.DateOnly, v); err != nil {
		e.Add(field, "format YYYY-MM-DD")
	}
}

// ReturnInput: keadaan aset saat dikembalikan; condition kosong = kondisi aset tidak diubah.
type ReturnInput struct {
	Condition string `json:"condition"`
	Note      string `json:"note"`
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

	Status           string `json:"status"` // kosong = aktif saat dibuat, tidak berubah saat diubah
	Location         string `json:"location"`
	WarrantyUntil    string `json:"warranty_until"`
	UsefulLifeMonths int    `json:"useful_life_months"`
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

	ReturnCondition string `json:"return_condition"`
	ReturnNote      string `json:"return_note"`
}

func normalize(in *Input) {
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	in.Category = strings.ToLower(strings.TrimSpace(in.Category))
	in.SerialNo = strings.TrimSpace(in.SerialNo)
	in.PurchaseDate = strings.TrimSpace(in.PurchaseDate)
	in.Condition = strings.ToLower(strings.TrimSpace(in.Condition))
	in.Notes = strings.TrimSpace(in.Notes)
	in.Status = strings.ToLower(strings.TrimSpace(in.Status))
	in.Location = strings.TrimSpace(in.Location)
	in.WarrantyUntil = strings.TrimSpace(in.WarrantyUntil)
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
	if in.Status != "" && !statuses[in.Status] {
		e.Add("status", "pilih active|repair|lost|disposed")
	}
	checkDate(e, "purchase_date", in.PurchaseDate)
	checkDate(e, "warranty_until", in.WarrantyUntil)
	if in.UsefulLifeMonths < 0 || in.UsefulLifeMonths > 600 {
		e.Add("useful_life_months", "0–600 bulan")
	}
	validate.MaxLen(e, "location", in.Location, 120)
	if in.PurchasePrice < 0 {
		e.Add("purchase_price", "tidak boleh negatif")
	}
	validate.MaxLen(e, "serial_no", in.SerialNo, 100)
	validate.MaxLen(e, "notes", in.Notes, 500)
	return e
}
