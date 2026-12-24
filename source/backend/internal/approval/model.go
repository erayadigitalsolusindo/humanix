// Package approval: mesin approval bertingkat untuk cuti, koreksi presensi, lembur, dan reimbursement.
//
// Tahap dibentuk saat pengajuan dibuat (Start) dari alur yang dikonfigurasi. Bila tidak ada alur,
// pengajuan tetap satu tahap oleh pemegang izin modul:approve (perilaku lama).
package approval

import (
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"

	"eraya-hr/backend/internal/auth"
)

const (
	TypeLeave         = "leave"
	TypeCorrection    = "attendance_correction"
	TypeOvertime      = "overtime"
	TypeReimbursement = "reimbursement"
	TypeCashAdvance   = "cash_advance"
	TypeRemoteWork    = "remote_work"
)

var (
	Types = []string{TypeLeave, TypeCorrection, TypeOvertime, TypeReimbursement, TypeCashAdvance, TypeRemoteWork}
	Kinds = []string{"supervisor", "role", "account"}

	ErrNotFound     = errors.New("data tidak ditemukan")
	ErrForbidden    = errors.New("bukan penyetuju tahap ini")
	ErrSelfApproval = errors.New("tidak boleh menyetujui pengajuan sendiri")
)

type InputError struct{ Fields map[string]string }

func (e *InputError) Error() string { return "input tidak valid" }

// Modules: modul RBAC yang izin approve-nya memutus tahap 'permission' per jenis pengajuan.
var Modules = map[string]string{
	TypeLeave:         "leave",
	TypeCorrection:    "attendance",
	TypeOvertime:      "overtime",
	TypeReimbursement: "reimbursements",
	TypeCashAdvance:   "cash_advances",
	TypeRemoteWork:    "attendance",
}

// Actor adalah pemutus approval. CanApprove = izin modul:approve untuk tahap 'permission' (pengajuan tanpa alur).
// Approvable dipakai kotak masuk: jenis pengajuan yang modulnya boleh di-approve akun ini.
type Actor struct {
	AccountID  uuid.UUID
	Role       string
	CanApprove bool
	Approvable []string
}

// InboxActor membentuk aktor kotak masuk dari izin pengguna.
func InboxActor(p auth.Principal) Actor {
	a := Actor{AccountID: p.AccountID, Role: p.Role, Approvable: []string{}}
	for _, t := range Types {
		if p.Can(Modules[t], "approve") {
			a.Approvable = append(a.Approvable, t)
		}
	}
	return a
}

func ActorFrom(p auth.Principal, module string) Actor {
	return Actor{AccountID: p.AccountID, Role: p.Role, CanApprove: p.Can(module, "approve")}
}

// allowed: owner boleh memutus tahap apa pun; tahap role untuk pemegang peran itu; tahap supervisor/account
// untuk akun yang ditunjuk atau penerima delegasinya.
func allowed(a Actor, kind, role string, approver *uuid.UUID, delegated bool) bool {
	if a.Role == "owner" {
		return true
	}
	switch kind {
	case "role":
		return role != "" && a.Role == role
	case "permission":
		return a.CanApprove
	}
	return approver != nil && (*approver == a.AccountID || delegated)
}

func validType(t string) bool { return slices.Contains(Types, t) }

type FlowStep struct {
	ID                uuid.UUID  `json:"id"`
	RequestType       string     `json:"request_type"`
	DepartmentID      *uuid.UUID `json:"department_id"`
	DepartmentName    string     `json:"department_name,omitempty"`
	StepNo            int        `json:"step_no"`
	ApproverKind      string     `json:"approver_kind"`
	ApproverRole      string     `json:"approver_role,omitempty"`
	ApproverAccountID *uuid.UUID `json:"approver_account_id,omitempty"`
	ApproverName      string     `json:"approver_name,omitempty"`
}

type StepInput struct {
	ApproverKind      string     `json:"approver_kind"`
	ApproverRole      string     `json:"approver_role"`
	ApproverAccountID *uuid.UUID `json:"approver_account_id"`
}

// FlowInput mengganti seluruh tahap satu alur (jenis + departemen). Steps kosong = hapus alur.
type FlowInput struct {
	RequestType  string      `json:"request_type"`
	DepartmentID *uuid.UUID  `json:"department_id"`
	Steps        []StepInput `json:"steps"`
}

type Step struct {
	StepNo            int        `json:"step_no"`
	ApproverKind      string     `json:"approver_kind"`
	ApproverRole      string     `json:"approver_role,omitempty"`
	ApproverAccountID *uuid.UUID `json:"approver_account_id,omitempty"`
	ApproverName      string     `json:"approver_name,omitempty"`
	Status            string     `json:"status"`
	DecidedByName     string     `json:"decided_by_name,omitempty"`
	DecidedAt         *time.Time `json:"decided_at,omitempty"`
	Note              string     `json:"note,omitempty"`
}

type InboxItem struct {
	RequestType  string    `json:"request_type"`
	RequestID    uuid.UUID `json:"request_id"`
	EmployeeID   uuid.UUID `json:"employee_id"`
	EmployeeName string    `json:"employee_name"`
	Summary      string    `json:"summary"`
	StepNo       int       `json:"step_no"`
	TotalSteps   int       `json:"total_steps"`
	CreatedAt    time.Time `json:"created_at"`
}

// Account: anggota perusahaan untuk pemilih penerima delegasi (hanya id & nama).
type Account struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type Delegation struct {
	ID              uuid.UUID `json:"id"`
	FromAccountID   uuid.UUID `json:"from_account_id"`
	FromAccountName string    `json:"from_account_name"`
	ToAccountID     uuid.UUID `json:"to_account_id"`
	ToAccountName   string    `json:"to_account_name"`
	StartDate       string    `json:"start_date"`
	EndDate         string    `json:"end_date"`
	Reason          string    `json:"reason,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
}

type DelegationInput struct {
	FromAccountID *uuid.UUID `json:"from_account_id"` // kosong = akun yang login
	ToAccountID   uuid.UUID  `json:"to_account_id"`
	StartDate     string     `json:"start_date"`
	EndDate       string     `json:"end_date"`
	Reason        string     `json:"reason"`
}
