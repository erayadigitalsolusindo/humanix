package payroll

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

type InputError struct{ Fields map[string]string }

func (e *InputError) Error() string { return "input tidak valid" }

var (
	ErrNotFound            = errors.New("tidak ditemukan")
	ErrConflict            = errors.New("sudah ada")
	ErrInvalidState        = errors.New("state tidak valid")
	ErrMapping             = errors.New("mapping akun IAS belum lengkap")
	ErrNotConfigured       = errors.New("IAS belum dikonfigurasi")
	ErrInsufficientBalance = errors.New("saldo kas kecil tidak cukup")
)

type Component struct {
	ID        uuid.UUID `json:"id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	Type      string    `json:"type"`
	IsFixed   bool      `json:"is_fixed"`
	IsTaxable bool      `json:"is_taxable"`
	SortOrder int       `json:"sort_order"`
	IsActive  bool      `json:"is_active"`
}

type ComponentInput struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	Type      string `json:"type"`
	IsFixed   *bool  `json:"is_fixed"`
	IsTaxable *bool  `json:"is_taxable"`
	SortOrder int    `json:"sort_order"`
}

// SalaryItem adalah komponen gaji yang melekat pada seorang karyawan.
type SalaryItem struct {
	ComponentID uuid.UUID `json:"component_id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Type        string    `json:"type"`
	Amount      int64     `json:"amount"`
}

type SalaryItemInput struct {
	ComponentID uuid.UUID `json:"component_id"`
	Amount      int64     `json:"amount"`
}

type Run struct {
	ID             uuid.UUID  `json:"id"`
	Period         string     `json:"period"`
	RunType        string     `json:"run_type"`
	RunNo          string     `json:"run_no"`
	Status         string     `json:"status"`
	GrossTotal     int64      `json:"gross_total"`
	DeductionTotal int64      `json:"deduction_total"`
	PPhTotal       int64      `json:"pph_total"`
	NetTotal       int64      `json:"net_total"`
	IASStatus      string     `json:"ias_status"`
	IASRef         *string    `json:"ias_ref"`
	IASJournalID   *string    `json:"ias_journal_id"`
	IASNumber      *string    `json:"ias_number"`
	IASEror        *string    `json:"ias_error"`
	IASPostedAt    *time.Time `json:"ias_posted_at"`
	CalculatedAt   *time.Time `json:"calculated_at"`
	FinalizedAt    *time.Time `json:"finalized_at"`
	ItemCount      int        `json:"item_count,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	// Pembatalan (HR-PR-04): run final dibatalkan; CorrectsRunID = run yang dikoreksi oleh run ini.
	CancelledAt       *time.Time `json:"cancelled_at"`
	CancelReason      string     `json:"cancel_reason,omitempty"`
	CorrectsRunID     *uuid.UUID `json:"corrects_run_id"`
	ReversalIASStatus string     `json:"reversal_ias_status"`
	ReversalIASRef    *string    `json:"reversal_ias_ref"`
	ReversalIASError  *string    `json:"reversal_ias_error"`
}

type BreakdownItem struct {
	Code      string     `json:"code"`
	Name      string     `json:"name"`
	Kind      string     `json:"kind"` // earning | deduction | alpa | late | overtime | kasbon | reimbursement | bpjs | bpjs_company | tax_dtp
	Amount    int64      `json:"amount"`
	Note      string     `json:"note,omitempty"`
	AdvanceID *uuid.UUID `json:"advance_id,omitempty"`
	ReimbID   *uuid.UUID `json:"reimb_id,omitempty"`
}

type Item struct {
	ID              uuid.UUID       `json:"id"`
	RunID           uuid.UUID       `json:"run_id"`
	Period          string          `json:"period,omitempty"`
	RunType         string          `json:"run_type,omitempty"`
	EmployeeID      uuid.UUID       `json:"employee_id"`
	EmployeeName    string          `json:"employee_name"`
	PositionName    string          `json:"position_name"`
	DepartmentName  string          `json:"department_name"`
	BaseSalary      int64           `json:"base_salary"`
	EarningsTotal   int64           `json:"earnings_total"`
	DeductionsTotal int64           `json:"deductions_total"`
	PPh21           int64           `json:"pph21"`
	NetPay          int64           `json:"net_pay"`
	PTKPStatus      string          `json:"ptkp_status"`
	TERCategory     string          `json:"ter_category"`
	TERRate         float64         `json:"ter_rate"`
	Breakdown       []BreakdownItem `json:"breakdown"`
	SlipNo          *string         `json:"slip_no"`
	// TaxType pph21|pph26 (pph21 berisi pajak terutang jenis itu); PPhDTP = bagian ditanggung pemerintah, tidak memotong gaji.
	TaxType string `json:"tax_type"`
	PPhDTP  int64  `json:"pph_dtp"`
}

type RunDetail struct {
	Run   Run    `json:"run"`
	Items []Item `json:"items"`
}

type RunInput struct {
	Period  string `json:"period"`
	RunType string `json:"run_type"`
	// correctsRunID diisi CancelRun saat membuat run koreksi (bukan dari klien).
	correctsRunID *uuid.UUID
}

type Overtime struct {
	ID           uuid.UUID `json:"id"`
	EmployeeID   uuid.UUID `json:"employee_id"`
	EmployeeName string    `json:"employee_name"`
	Date         string    `json:"date"`
	Hours        float64   `json:"hours"`
	Reason       string    `json:"reason"`
	Status       string    `json:"status"`
	Amount       int64     `json:"amount"`
	CreatedAt    time.Time `json:"created_at"`
}

type OvertimeInput struct {
	EmployeeID uuid.UUID `json:"employee_id"`
	Date       string    `json:"date"`
	Hours      float64   `json:"hours"`
	Reason     string    `json:"reason"`
}

type CashAdvance struct {
	ID               uuid.UUID `json:"id"`
	EmployeeID       uuid.UUID `json:"employee_id"`
	EmployeeName     string    `json:"employee_name"`
	Amount           int64     `json:"amount"`
	MonthlyDeduction int64     `json:"monthly_deduction"`
	Remaining        int64     `json:"remaining"`
	Note             string    `json:"note"`
	Status           string    `json:"status"`
	ReviewNote       string    `json:"review_note,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
}

type CashAdvanceInput struct {
	EmployeeID       uuid.UUID `json:"employee_id"`
	Amount           int64     `json:"amount"`
	MonthlyDeduction int64     `json:"monthly_deduction"`
	Note             string    `json:"note"`
}

// MappingKeys daftar kunci mapping akun jurnal payroll ke IAS.
var MappingKeys = []string{"expense_salary", "payable_tax", "payable_net", "receivable_loan", "payable_other", "expense_bpjs", "payable_bpjs", "expense_honorarium", "petty_cash", "petty_cash_source", "expense_petty_cash"}

// MappingLabels untuk tampilan.
var MappingLabels = map[string]string{
	"expense_salary":  "Beban gaji (debit)",
	"payable_tax":     "Utang PPh 21 (kredit)",
	"payable_net":     "Bank / kas pembayar gaji bersih (kredit)",
	"receivable_loan": "Piutang kasbon karyawan (kredit)",
	"payable_other":   "Utang potongan lain (kredit)",
	"expense_bpjs":    "Beban iuran BPJS perusahaan (debit)",
	"payable_bpjs":    "Utang iuran BPJS (kredit)",
	// Jurnal honorarium bukan pegawai: beban honorarium (debit), utang PPh 21 (payable_tax), kas/bank (payable_net).
	"expense_honorarium": "Beban honorarium bukan pegawai (debit)",
	// Jurnal kas kecil: top up = kas kecil (debit) / sumber dana (kredit); pengeluaran = beban (debit) / kas kecil (kredit).
	"petty_cash":         "Kas kecil",
	"petty_cash_source":  "Bank / kas sumber top up kas kecil (kredit)",
	"expense_petty_cash": "Beban pengeluaran kas kecil (debit)",
}
