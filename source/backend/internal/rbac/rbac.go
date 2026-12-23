// Package rbac: katalog modul × aksi dan peran bawaan tiap perusahaan.
// Peran disimpan di tabel roles/role_permissions (per perusahaan); daftar di sini
// dipakai saat perusahaan dibuat dan untuk validasi.
package rbac

import "slices"

var (
	// Satu modul ≈ satu menu, supaya izin bisa diatur rinci per menu.
	// web & mobile = izin kanal: boleh masuk aplikasi web / mobile.
	Modules = []string{
		"organization", "employees", "employee_fields", "assets", "kpi", "recruitment",
		"attendance", "tracking", "tasks", "leave",
		"payroll", "overtime", "cash_advances", "reimbursements", "petty_cash", "reports", "tax_withholders",
		"announcements", "members", "app_access", "settings", "ias", "api_clients", "audit", "web", "mobile",
	}
	Actions = []string{"view", "create", "edit", "delete", "approve"}

	// ModuleActions = aksi yang bermakna per modul (yang dicek route). Modul inti tetap semua aksi.
	ModuleActions = map[string][]string{
		"employee_fields": {"create", "edit", "delete"},
		"assets":          {"view", "create", "edit", "delete"},
		"kpi":             {"view", "edit", "delete"},
		"recruitment":     {"view", "create", "edit", "delete"},
		"tracking":        {"view", "edit", "approve"},
		"tasks":           {"view", "edit"},
		"overtime":        {"view", "create", "approve"},
		"cash_advances":   {"view", "create", "approve"},
		"reimbursements":  {"view", "create", "approve"},
		"petty_cash":      {"view", "create", "approve"},
		"reports":         {"view", "approve"},
		"tax_withholders": {"view", "edit"},
		"announcements":   {"view", "edit"},
		"app_access":      {"view", "edit"}, // akses HR/IAS per anggota + ganti sandi akun ber-akses IAS
		"settings":        {"view", "edit"},
		"ias":             {"view", "edit"},
		"api_clients":     {"view", "edit"},
		"audit":           {"view"},
		"web":             {"view"},
		"mobile":          {"view"},
	}
)

// ActionsOf mengembalikan aksi yang berlaku untuk modul.
func ActionsOf(module string) []string {
	if a, ok := ModuleActions[module]; ok {
		return a
	}
	return Actions
}

// Perm adalah satu izin: modul + aksi, mis. payroll:create.
type Perm struct {
	Module string `json:"module"`
	Action string `json:"action"`
}

func (p Perm) String() string { return p.Module + ":" + p.Action }

// Valid benar bila modul dan aksi ada di katalog.
func Valid(p Perm) bool {
	return slices.Contains(Modules, p.Module) && slices.Contains(ActionsOf(p.Module), p.Action)
}

// Role adalah peran bawaan beserta izinnya.
type Role struct {
	Name  string `json:"name"`
	Label string `json:"label"` // nama tampilan bawaan
	Perms []Perm `json:"perms"`
}

var webMobile = []Perm{{"web", "view"}, {"mobile", "view"}}

// DefaultRoles adalah peran sistem yang dibuat otomatis untuk setiap perusahaan baru.
var DefaultRoles = []Role{
	{"owner", "Pemilik", allPerms()},
	{"admin_hr", "Admin Human Resource", append([]Perm{
		{"organization", "view"}, {"organization", "edit"},
		{"employees", "view"}, {"employees", "create"}, {"employees", "edit"}, {"employees", "delete"},
		{"employee_fields", "create"}, {"employee_fields", "edit"}, {"employee_fields", "delete"},
		{"assets", "view"}, {"assets", "create"}, {"assets", "edit"}, {"assets", "delete"},
		{"kpi", "view"}, {"kpi", "edit"}, {"kpi", "delete"},
		{"recruitment", "view"}, {"recruitment", "create"}, {"recruitment", "edit"}, {"recruitment", "delete"},
		{"attendance", "view"}, {"attendance", "edit"}, {"attendance", "approve"},
		{"tracking", "view"}, {"tracking", "edit"}, {"tracking", "approve"},
		{"tasks", "view"}, {"tasks", "edit"},
		{"leave", "view"}, {"leave", "edit"}, {"leave", "approve"},
		{"payroll", "view"}, {"payroll", "create"}, {"payroll", "edit"}, {"payroll", "approve"},
		{"overtime", "view"}, {"overtime", "create"}, {"overtime", "approve"},
		{"cash_advances", "view"}, {"cash_advances", "create"}, {"cash_advances", "approve"},
		{"reimbursements", "view"}, {"reimbursements", "create"}, {"reimbursements", "approve"},
		{"petty_cash", "view"}, {"petty_cash", "create"}, {"petty_cash", "approve"},
		{"reports", "view"}, {"reports", "approve"},
		{"tax_withholders", "view"}, {"tax_withholders", "edit"},
		{"members", "view"}, {"members", "create"}, {"members", "edit"},
		{"announcements", "view"}, {"announcements", "edit"},
		{"settings", "view"}, {"settings", "edit"},
		{"ias", "view"}, {"ias", "edit"},
		{"api_clients", "view"}, {"api_clients", "edit"},
		{"audit", "view"},
	}, webMobile...)},
	{"payroll_staff", "Staf Payroll", append([]Perm{
		{"employees", "view"}, {"attendance", "view"}, {"leave", "view"},
		{"payroll", "view"}, {"payroll", "create"}, {"payroll", "edit"},
		{"overtime", "view"}, {"overtime", "create"}, {"cash_advances", "view"}, {"cash_advances", "create"},
		{"reimbursements", "view"}, {"reimbursements", "create"},
		{"petty_cash", "view"}, {"petty_cash", "create"}, {"reports", "view"},
		{"tax_withholders", "view"}, {"tax_withholders", "edit"},
		{"settings", "view"}, {"announcements", "view"}, {"ias", "view"}, {"api_clients", "view"},
	}, webMobile...)},
	{"manager", "Manajer", append([]Perm{
		{"employees", "view"},
		{"attendance", "view"}, {"attendance", "approve"},
		{"tracking", "view"}, {"tracking", "approve"}, {"tasks", "view"},
		{"leave", "view"}, {"leave", "approve"},
	}, webMobile...)},
	{"employee", "Karyawan", []Perm{
		{"attendance", "view"}, {"attendance", "create"},
		{"leave", "view"}, {"leave", "create"},
		{"mobile", "view"},
	}},
	{"auditor", "Auditor", append([]Perm{
		{"organization", "view"}, {"employees", "view"}, {"assets", "view"}, {"kpi", "view"},
		{"recruitment", "view"}, {"attendance", "view"}, {"tracking", "view"}, {"tasks", "view"},
		{"leave", "view"}, {"payroll", "view"}, {"overtime", "view"}, {"cash_advances", "view"},
		{"reimbursements", "view"}, {"petty_cash", "view"}, {"reports", "view"},
		{"tax_withholders", "view"}, {"members", "view"}, {"app_access", "view"}, {"announcements", "view"},
		{"settings", "view"}, {"ias", "view"}, {"api_clients", "view"}, {"audit", "view"},
	}, webMobile...)},
}

// All mengembalikan semua izin katalog (dipakai peran owner/Administrator yang selalu punya segalanya).
func All() []Perm { return allPerms() }

func allPerms() []Perm {
	var out []Perm
	for _, m := range Modules {
		for _, a := range ActionsOf(m) {
			out = append(out, Perm{Module: m, Action: a})
		}
	}
	return out
}
