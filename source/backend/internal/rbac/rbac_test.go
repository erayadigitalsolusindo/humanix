package rbac

import (
	"slices"
	"testing"
)

func TestDefaultRoles(t *testing.T) {
	seen := map[string]bool{}
	for _, r := range DefaultRoles {
		if r.Name == "" || seen[r.Name] {
			t.Fatalf("nama peran kosong/ganda: %q", r.Name)
		}
		seen[r.Name] = true
		if len(r.Perms) == 0 {
			t.Fatalf("peran %s tanpa izin", r.Name)
		}
		dup := map[Perm]bool{}
		for _, p := range r.Perms {
			if !Valid(p) {
				t.Fatalf("peran %s punya izin tidak dikenal: %v", r.Name, p)
			}
			if dup[p] {
				t.Fatalf("peran %s punya izin ganda: %v", r.Name, p)
			}
			dup[p] = true
		}
	}
	for m := range ModuleActions {
		if !slices.Contains(Modules, m) {
			t.Fatalf("ModuleActions memuat modul tak dikenal %s", m)
		}
	}
	if Valid(Perm{"reports", "delete"}) || !Valid(Perm{"payroll", "delete"}) {
		t.Fatal("Valid harus mengikuti aksi per modul")
	}
	if !seen["owner"] || !seen["employee"] || !seen["auditor"] {
		t.Fatal("peran wajib belum lengkap")
	}
	owner := DefaultRoles[0]
	if len(owner.Perms) != len(allPerms()) {
		t.Fatalf("owner harus punya semua izin, dapat %d", len(owner.Perms))
	}
}
