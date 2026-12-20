// Package directory: akun, organisasi, perusahaan, keanggotaan, dan peran.
package directory

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// InputError membawa galat validasi per field (dipetakan ke details.fields).
type InputError struct{ Fields map[string]string }

func (e *InputError) Error() string { return "input tidak valid" }

var (
	ErrEmailTaken     = errors.New("email sudah terdaftar")
	ErrNoOrganization = errors.New("akun belum terhubung ke organisasi")
)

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
}

type Company struct {
	ID             uuid.UUID `json:"id"`
	OrganizationID uuid.UUID `json:"organization_id"`
	Name           string    `json:"name"`
	LegalName      string    `json:"legal_name,omitempty"`
	NPWP           string    `json:"npwp,omitempty"`
	Timezone       string    `json:"timezone"`
	CreatedAt      time.Time `json:"created_at"`
}

type Member struct {
	AccountID uuid.UUID `json:"account_id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	RoleID    uuid.UUID `json:"role_id"`
	Role      string    `json:"role"`
	JoinedAt  time.Time `json:"joined_at"`
}

type Role struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	IsSystem    bool      `json:"is_system"`
	Permissions []string  `json:"permissions"`
}
