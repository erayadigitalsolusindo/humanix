package rbac

import "testing"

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
	if !seen["owner"] || !seen["employee"] || !seen["auditor"] {
		t.Fatal("peran wajib belum lengkap")
	}
	owner := DefaultRoles[0]
	if len(owner.Perms) != len(Modules)*len(Actions) {
		t.Fatalf("owner harus punya semua izin, dapat %d", len(owner.Perms))
	}
}
