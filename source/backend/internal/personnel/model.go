// Package personnel: dokumen karyawan (HR-EMP-04) dan data keluarga & tanggungan (HR-EMP-05).
package personnel

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"eraya-hr/backend/internal/platform/validate"
)

var (
	ErrNotFound         = errors.New("data tidak ditemukan")
	ErrEmployeeNotFound = errors.New("karyawan tidak ditemukan")
)

type InputError struct{ Fields map[string]string }

func (e *InputError) Error() string { return "input tidak valid" }

// MaxContent batas panjang data URL berkas (±3 MB biner setelah base64).
const MaxContent = 4_000_000

var docTypes = map[string]bool{"ktp": true, "npwp": true, "kk": true, "ijazah": true, "kontrak": true, "sertifikat": true, "bpjs": true, "lainnya": true}

var relations = map[string]bool{"spouse": true, "child": true, "parent": true, "sibling": true, "other": true}

// Document metadata dokumen; isi berkas diambil lewat endpoint terpisah.
type Document struct {
	ID           uuid.UUID `json:"id"`
	EmployeeID   uuid.UUID `json:"employee_id"`
	EmployeeName string    `json:"employee_name,omitempty"`
	DocType      string    `json:"doc_type"`
	Title        string    `json:"title"`
	DocNumber    string    `json:"doc_number"`
	IssuedOn     *string   `json:"issued_on"`
	ExpiresOn    *string   `json:"expires_on"`
	Notes        string    `json:"notes"`
	FileName     string    `json:"file_name"`
	SizeBytes    int       `json:"size_bytes"`
	Expired      bool      `json:"expired"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// DocumentInput: Content wajib saat membuat; saat mengubah kosong = berkas tetap.
type DocumentInput struct {
	DocType   string `json:"doc_type"`
	Title     string `json:"title"`
	DocNumber string `json:"doc_number"`
	IssuedOn  string `json:"issued_on"`
	ExpiresOn string `json:"expires_on"`
	Notes     string `json:"notes"`
	FileName  string `json:"file_name"`
	Content   string `json:"content"`
}

func validDate(s string) bool {
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

func (in *DocumentInput) normalize() {
	in.DocType = strings.ToLower(strings.TrimSpace(in.DocType))
	in.Title, in.DocNumber = strings.TrimSpace(in.Title), strings.TrimSpace(in.DocNumber)
	in.IssuedOn, in.ExpiresOn = strings.TrimSpace(in.IssuedOn), strings.TrimSpace(in.ExpiresOn)
	in.Notes, in.FileName = strings.TrimSpace(in.Notes), strings.TrimSpace(in.FileName)
}

func (in *DocumentInput) validate(creating bool) validate.Errors {
	e := validate.Errors{}
	if !docTypes[in.DocType] {
		e.Add("doc_type", "nilai tidak dikenal")
	}
	validate.Required(e, "title", in.Title)
	validate.MaxLen(e, "title", in.Title, 120)
	validate.MaxLen(e, "doc_number", in.DocNumber, 60)
	validate.MaxLen(e, "notes", in.Notes, 500)
	if in.IssuedOn != "" && !validDate(in.IssuedOn) {
		e.Add("issued_on", "format YYYY-MM-DD")
	}
	if in.ExpiresOn != "" && !validDate(in.ExpiresOn) {
		e.Add("expires_on", "format YYYY-MM-DD")
	}
	if in.IssuedOn != "" && in.ExpiresOn != "" && in.ExpiresOn < in.IssuedOn {
		e.Add("expires_on", "tidak boleh sebelum tanggal terbit")
	}
	if creating || in.Content != "" {
		validate.Required(e, "file_name", in.FileName)
		validate.MaxLen(e, "file_name", in.FileName, 200)
		switch {
		case in.Content == "":
			e.Add("content", "wajib diisi")
		case !strings.HasPrefix(in.Content, "data:image/") && !strings.HasPrefix(in.Content, "data:application/pdf"):
			e.Add("content", "harus gambar atau PDF (data URL)")
		case len(in.Content) > MaxContent:
			e.Add("content", "berkas terlalu besar (maks ±3 MB)")
		}
	}
	return e
}

// approxBytes: ukuran biner dari data URL base64.
func approxBytes(dataURL string) int {
	if i := strings.IndexByte(dataURL, ','); i >= 0 {
		return (len(dataURL) - i - 1) * 3 / 4
	}
	return len(dataURL)
}

type FamilyMember struct {
	ID          uuid.UUID `json:"id"`
	EmployeeID  uuid.UUID `json:"employee_id"`
	Name        string    `json:"name"`
	Relation    string    `json:"relation"`
	NIK         string    `json:"nik"`
	BirthDate   *string   `json:"birth_date"`
	Gender      string    `json:"gender"`
	IsDependent bool      `json:"is_dependent"`
	BPJSCovered bool      `json:"bpjs_covered"`
	Notes       string    `json:"notes"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type FamilyInput struct {
	Name        string `json:"name"`
	Relation    string `json:"relation"`
	NIK         string `json:"nik"`
	BirthDate   string `json:"birth_date"`
	Gender      string `json:"gender"`
	IsDependent bool   `json:"is_dependent"`
	BPJSCovered bool   `json:"bpjs_covered"`
	Notes       string `json:"notes"`
}

func (in *FamilyInput) validate() validate.Errors {
	in.Name, in.Relation, in.NIK = strings.TrimSpace(in.Name), strings.ToLower(strings.TrimSpace(in.Relation)), strings.TrimSpace(in.NIK)
	in.BirthDate, in.Gender, in.Notes = strings.TrimSpace(in.BirthDate), strings.ToLower(strings.TrimSpace(in.Gender)), strings.TrimSpace(in.Notes)
	e := validate.Errors{}
	validate.Required(e, "name", in.Name)
	validate.MaxLen(e, "name", in.Name, 120)
	if !relations[in.Relation] {
		e.Add("relation", "nilai tidak dikenal")
	}
	if in.NIK != "" && (len(in.NIK) != 16 || strings.Trim(in.NIK, "0123456789") != "") {
		e.Add("nik", "harus 16 digit")
	}
	if in.BirthDate != "" && !validDate(in.BirthDate) {
		e.Add("birth_date", "format YYYY-MM-DD")
	}
	if in.Gender != "" && in.Gender != "male" && in.Gender != "female" {
		e.Add("gender", "nilai tidak dikenal")
	}
	validate.MaxLen(e, "notes", in.Notes, 500)
	return e
}

// FamilySummary: daftar keluarga + saran PTKP/BPJS (informasi saja, payroll tetap memakai data karyawan).
type FamilySummary struct {
	Items                    []FamilyMember `json:"items"`
	Dependents               int            `json:"dependents"`
	CurrentPTKP              string         `json:"current_ptkp"`
	SuggestedPTKP            string         `json:"suggested_ptkp"`
	CurrentBPJSFamilyExtra   int            `json:"current_bpjs_family_extra"`
	SuggestedBPJSFamilyExtra int            `json:"suggested_bpjs_family_extra"`
}

// suggest menghitung saran PTKP dan jumlah peserta BPJS Kesehatan tambahan.
// PTKP: tanggungan (bukan pasangan) maks 3; karyawan wanita kawin = TK (PMK 168/2023, kecuali dibuktikan lain).
// BPJS Kesehatan: gaji menanggung pasangan + maks 3 anak; selebihnya peserta tambahan (1%/orang).
func suggest(items []FamilyMember, employeeGender string) (dependents int, ptkp string, bpjsExtra int) {
	spouse, children := false, 0
	for _, m := range items {
		if m.Relation == "spouse" {
			spouse = true
		} else if m.IsDependent {
			dependents++
		}
		if m.BPJSCovered {
			switch m.Relation {
			case "spouse":
			case "child":
				children++
			default:
				bpjsExtra++
			}
		}
	}
	if children > 3 {
		bpjsExtra += children - 3
	}
	n := min(dependents, 3)
	if spouse && employeeGender != "female" {
		return dependents, fmt.Sprintf("K/%d", n), bpjsExtra
	}
	if spouse { // wanita kawin: hanya PTKP diri sendiri
		return dependents, "TK/0", bpjsExtra
	}
	return dependents, fmt.Sprintf("TK/%d", n), bpjsExtra
}
