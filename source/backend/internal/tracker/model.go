// Package tracker: manajemen klien dan tugas untuk time tracker.
package tracker

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrNotFound = errors.New("data tidak ditemukan")
	ErrConflict = errors.New("data sudah ada")
	ErrInUse    = errors.New("klien masih dipakai")
)

type InputError struct{ Fields map[string]string }

func (e *InputError) Error() string { return "input tidak valid" }

type Client struct {
	ID           uuid.UUID `json:"id"`
	Name         string    `json:"name"`
	ContactName  string    `json:"contact_name,omitempty"`
	ContactEmail string    `json:"contact_email,omitempty"`
	Phone        string    `json:"phone,omitempty"`
	Note         string    `json:"note,omitempty"`
	IsActive     bool      `json:"is_active"`
	CreatedAt    time.Time `json:"created_at"`
	// Ringkasan untuk daftar klien.
	OpenTasks   int        `json:"open_tasks"`
	Visits      int        `json:"visits"`
	LastVisitAt *time.Time `json:"last_visit_at,omitempty"`
}

type ClientInput struct {
	Name         string `json:"name"`
	ContactName  string `json:"contact_name"`
	ContactEmail string `json:"contact_email"`
	Phone        string `json:"phone"`
	Note         string `json:"note"`
	IsActive     *bool  `json:"is_active"` // kosong = aktif (tambah) atau tetap (ubah)
}

type Task struct {
	ID               uuid.UUID  `json:"id"`
	ClientID         *uuid.UUID `json:"client_id,omitempty"`
	ClientName       string     `json:"client_name,omitempty"`
	Title            string     `json:"title"`
	Description      string     `json:"description,omitempty"`
	Status           string     `json:"status"`
	DueDate          *string    `json:"due_date,omitempty"`
	AssignedEmployee *uuid.UUID `json:"assigned_employee_id,omitempty"`
	AssignedName     string     `json:"assigned_name,omitempty"`
	TrackedMinutes   int        `json:"tracked_minutes"` // jumlah waktu kerja tercatat, termasuk timer berjalan
	CreatedAt        time.Time  `json:"created_at"`
}

type TaskInput struct {
	ClientID         *uuid.UUID `json:"client_id"`
	Title            string     `json:"title"`
	Description      string     `json:"description"`
	Status           string     `json:"status"`
	DueDate          string     `json:"due_date"`
	AssignedEmployee *uuid.UUID `json:"assigned_employee_id"`
}
