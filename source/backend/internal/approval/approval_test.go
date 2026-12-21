package approval

import (
	"testing"

	"github.com/google/uuid"
)

func TestAllowed(t *testing.T) {
	me, other := uuid.New(), uuid.New()
	cases := []struct {
		name      string
		a         Actor
		kind      string
		role      string
		approver  *uuid.UUID
		delegated bool
		want      bool
	}{
		{"owner selalu boleh", Actor{AccountID: me, Role: "owner"}, "account", "", &other, false, true},
		{"peran cocok", Actor{AccountID: me, Role: "admin_hr"}, "role", "admin_hr", nil, false, true},
		{"peran beda", Actor{AccountID: me, Role: "manager"}, "role", "admin_hr", nil, false, false},
		{"izin modul tidak cukup untuk tahap akun", Actor{AccountID: me, Role: "admin_hr", CanApprove: true}, "account", "", &other, false, false},
		{"atasan langsung", Actor{AccountID: me, Role: "employee"}, "supervisor", "", &me, false, true},
		{"penerima delegasi", Actor{AccountID: me, Role: "employee"}, "supervisor", "", &other, true, true},
		{"tahap izin: pemegang modul:approve", Actor{AccountID: me, Role: "admin_hr", CanApprove: true}, "permission", "", nil, false, true},
		{"tahap izin: tanpa izin", Actor{AccountID: me, Role: "employee"}, "permission", "", nil, false, false},
		{"atasan tanpa akun", Actor{AccountID: me, Role: "manager"}, "supervisor", "", nil, false, false},
	}
	for _, c := range cases {
		if got := allowed(c.a, c.kind, c.role, c.approver, c.delegated); got != c.want {
			t.Errorf("%s: dapat %v, mau %v", c.name, got, c.want)
		}
	}
}
