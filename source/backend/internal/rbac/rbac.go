// Package rbac: katalog modul × aksi dan peran bawaan tiap perusahaan.
// Peran disimpan di tabel roles/role_permissions (per perusahaan); daftar di sini
// dipakai saat perusahaan dibuat dan untuk validasi.
package rbac

import "slices"

var (
	Modules = []string{"organization", "employees", "attendance", "leave", "payroll", "members", "settings", "audit"}
	Actions = []string{"view", "create", "edit", "delete", "approve"}
)

// Perm adalah satu izin: modul + aksi, mis. payroll:create.
type Perm struct {
	Module string `json:"module"`
	Action string `json:"action"`
}

func (p Perm) String() string { return p.Module + ":" + p.Action }

// Valid benar bila modul dan aksi ada di katalog.
func Valid(p Perm) bool {
	return slices.Contains(Modules, p.Module) && slices.Contains(Actions, p.Action)
}

// Role adalah peran bawaan beserta izinnya.
type Role struct {
	Name  string `json:"name"`
	Perms []Perm `json:"perms"`
}

// DefaultRoles adalah peran sistem yang dibuat otomatis untuk setiap perusahaan baru.
var DefaultRoles = []Role{
	{"owner", allPerms()},
	{"admin_hr", []Perm{
		{"organization", "view"}, {"organization", "edit"},
		{"employees", "view"}, {"employees", "create"}, {"employees", "edit"}, {"employees", "delete"},
		{"attendance", "view"}, {"attendance", "edit"}, {"attendance", "approve"},
		{"leave", "view"}, {"leave", "edit"}, {"leave", "approve"},
		{"payroll", "view"}, {"payroll", "create"}, {"payroll", "edit"}, {"payroll", "approve"},
		{"members", "view"}, {"members", "create"}, {"members", "edit"},
		{"settings", "view"}, {"settings", "edit"},
		{"audit", "view"},
	}},
	{"payroll_staff", []Perm{
		{"employees", "view"}, {"attendance", "view"}, {"leave", "view"},
		{"payroll", "view"}, {"payroll", "create"}, {"payroll", "edit"},
		{"settings", "view"},
	}},
	{"manager", []Perm{
		{"employees", "view"},
		{"attendance", "view"}, {"attendance", "approve"},
		{"leave", "view"}, {"leave", "approve"},
	}},
	{"employee", []Perm{
		{"attendance", "view"}, {"attendance", "create"},
		{"leave", "view"}, {"leave", "create"},
	}},
	{"auditor", []Perm{
		{"organization", "view"}, {"employees", "view"}, {"attendance", "view"},
		{"leave", "view"}, {"payroll", "view"}, {"members", "view"},
		{"settings", "view"}, {"audit", "view"},
	}},
}

func allPerms() []Perm {
	out := make([]Perm, 0, len(Modules)*len(Actions))
	for _, m := range Modules {
		for _, a := range Actions {
			out = append(out, Perm{Module: m, Action: a})
		}
	}
	return out
}
