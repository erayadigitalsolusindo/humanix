// Package directory: akun, organisasi, perusahaan, keanggotaan, dan peran.
package directory

import (
	"errors"
	"time"

	"github.com/google/uuid"

	"eraya-hr/backend/internal/integration/ias"
)

// InputError membawa galat validasi per field (dipetakan ke details.fields).
type InputError struct{ Fields map[string]string }

func (e *InputError) Error() string { return "input tidak valid" }

var (
	ErrEmailTaken     = errors.New("email sudah terdaftar")
	ErrNotOrgOwner    = errors.New("bukan pemilik organisasi")
	ErrBrandOwner     = errors.New("bukan pemilik organisasi utama")
	ErrIASOff         = errors.New("IAS belum dihubungkan di server")
	ErrOwnerRole      = errors.New("peran owner tidak bisa diberikan atau diubah")
	ErrOwnerApp       = errors.New("akses HR owner tidak bisa dicabut")
	ErrSelfRole       = errors.New("tidak boleh mengubah peran sendiri")
	ErrMemberNotFound = errors.New("anggota tidak ditemukan")
	ErrAlreadyMember  = errors.New("akun sudah menjadi anggota perusahaan ini")
)

// MemberInput menambah anggota; name/password hanya dipakai bila akun dengan email itu belum ada.
type MemberInput struct {
	Email    string `json:"email"`
	Name     string `json:"name"`
	Password string `json:"password"`
	Role     string `json:"role"`
}

type RoleInput struct {
	Role string `json:"role"`
}

type PasswordInput struct {
	Password string `json:"password"`
}

// AppsInput: akses aplikasi anggota; ias_role wajib bila apps memuat ias.
type AppsInput struct {
	Apps    []string `json:"apps"`
	IASRole string   `json:"ias_role"`
}

type BootstrapInput struct {
	Email        string
	Name         string
	Password     string
	Organization string
	Company      string
}

type CompanyInput struct {
	Name      string `json:"name"`
	LegalName string `json:"legal_name"`
	NPWP      string `json:"npwp"`
	Code      string `json:"code"`
	// Terisi = perusahaan juga dibuat (atau ditautkan bila kredensialnya sudah ada) di IAS.
	IAS *ias.CompanySetup `json:"ias"`
}

type Company struct {
	ID             uuid.UUID `json:"id"`
	OrganizationID uuid.UUID `json:"organization_id"`
	Name           string    `json:"name"`
	LegalName      string    `json:"legal_name,omitempty"`
	NPWP           string    `json:"npwp,omitempty"`
	Timezone       string    `json:"timezone"`
	CreatedAt      time.Time `json:"created_at"`
	Code           string    `json:"code"`
	CanEdit        bool      `json:"can_edit"` // pemanggil pemilik organisasinya
	IASLinked      bool      `json:"ias_linked"`
	IASSyncPending bool      `json:"ias_sync_pending"`
	IASSyncError   string    `json:"ias_sync_error,omitempty"`
}

type Member struct {
	AccountID     uuid.UUID `json:"account_id"`
	Name          string    `json:"name"`
	Email         string    `json:"email"`
	Username      string    `json:"username,omitempty"`
	RoleID        uuid.UUID `json:"role_id"`
	Role          string    `json:"role"`
	EmailVerified bool      `json:"email_verified"`
	JoinedAt      time.Time `json:"joined_at"`
	// Akses aplikasi; dihilangkan dari respons bila pemanggil tanpa app_access:view.
	Apps           []string `json:"apps,omitzero"`
	IASRole        string   `json:"ias_role,omitempty"`
	IASSyncPending bool     `json:"ias_sync_pending,omitempty"`
	IASSyncError   string   `json:"ias_sync_error,omitempty"` // alasan pengiriman terakhir gagal
}

type Role struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Label       string    `json:"label"` // nama tampilan
	IsSystem    bool      `json:"is_system"`
	Permissions []string  `json:"permissions"`
}
