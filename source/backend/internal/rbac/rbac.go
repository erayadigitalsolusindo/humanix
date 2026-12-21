// Package rbac: katalog modul × aksi dan peran bawaan tiap perusahaan.
// Peran disimpan di tabel roles/role_permissions (per perusahaan); daftar di sini
// dipakai saat perusahaan dibuat dan untuk validasi.
package rbac

import "slices"

var (
	// web & mobile = izin kanal (hanya aksi view yang dipakai): boleh masuk aplikasi web / mobile.
	Modules = []string{"organization", "employees", "attendance", "leave", "payroll", "members", "settings", "audit", "web", "mobile"}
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

var webMobile = []Perm{{"web", "view"}, {"mobile", "view"}}

// DefaultRoles adalah peran sistem yang dibuat otomatis untuk setiap perusahaan baru.
var DefaultRoles = []Role{
	{"owner", allPerms()},
	{"admin_hr", append([]Perm{
		{"organization", "view"}, {"organization", "edit"},
		{"employees", "view"}, {"employees", "create"}, {"employees", "edit"}, {"employees", "delete"},
		{"attendance", "view"}, {"attendance", "edit"}, {"attendance", "approve"},
		{"leave", "view"}, {"leave", "edit"}, {"leave", "approve"},
		{"payroll", "view"}, {"payroll", "create"}, {"payroll", "edit"}, {"payroll", "approve"},
		{"members", "view"}, {"members", "create"}, {"members", "edit"},
		{"settings", "view"}, {"settings", "edit"},
		{"audit", "view"},
	}, webMobile...)},
	{"payroll_staff", append([]Perm{
		{"employees", "view"}, {"attendance", "view"}, {"leave", "view"},
		{"payroll", "view"}, {"payroll", "create"}, {"payroll", "edit"},
		{"settings", "view"},
	}, webMobile...)},
	{"manager", append([]Perm{
		{"employees", "view"},
		{"attendance", "view"}, {"attendance", "approve"},
		{"leave", "view"}, {"leave", "approve"},
	}, webMobile...)},
	{"employee", []Perm{
		{"attendance", "view"}, {"attendance", "create"},
		{"leave", "view"}, {"leave", "create"},
		{"mobile", "view"},
	}},
	{"auditor", append([]Perm{
		{"organization", "view"}, {"employees", "view"}, {"attendance", "view"},
		{"leave", "view"}, {"payroll", "view"}, {"members", "view"},
		{"settings", "view"}, {"audit", "view"},
	}, webMobile...)},
}

// All mengembalikan semua izin katalog (dipakai peran owner/Administrator yang selalu punya segalanya).
func All() []Perm { return allPerms() }

func allPerms() []Perm {
	out := make([]Perm, 0, len(Modules)*len(Actions))
	for _, m := range Modules {
		for _, a := range Actions {
			out = append(out, Perm{Module: m, Action: a})
		}
	}
	return out
}
