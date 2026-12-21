// Package announcement: pengumuman per perusahaan untuk beranda mobile; dikelola admin (settings:edit).
package announcement

import (
	"errors"
	"time"

	"github.com/google/uuid"

	"eraya-hr/backend/internal/platform/validate"
)

var ErrNotFound = errors.New("pengumuman tidak ditemukan")

type InputError struct{ Fields map[string]string }

func (e *InputError) Error() string { return "input tidak valid" }

type Announcement struct {
	ID        uuid.UUID `json:"id"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	StartsOn  *string   `json:"starts_on"`
	EndsOn    *string   `json:"ends_on"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Input struct {
	Title    string `json:"title"`
	Body     string `json:"body"`
	StartsOn string `json:"starts_on"`
	EndsOn   string `json:"ends_on"`
	IsActive *bool  `json:"is_active"`
}

func (in *Input) validate() validate.Errors {
	e := validate.Errors{}
	validate.Required(e, "title", in.Title)
	validate.MaxLen(e, "title", in.Title, 120)
	validate.MaxLen(e, "body", in.Body, 2000)
	var start, end time.Time
	var err error
	if in.StartsOn != "" {
		if start, err = time.Parse("2006-01-02", in.StartsOn); err != nil {
			e.Add("starts_on", "format YYYY-MM-DD")
		}
	}
	if in.EndsOn != "" {
		if end, err = time.Parse("2006-01-02", in.EndsOn); err != nil {
			e.Add("ends_on", "format YYYY-MM-DD")
		}
	}
	if !start.IsZero() && !end.IsZero() && end.Before(start) {
		e.Add("ends_on", "tidak boleh sebelum tanggal mulai")
	}
	return e
}
