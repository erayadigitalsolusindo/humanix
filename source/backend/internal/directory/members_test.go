package directory

import (
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestCheckAssignable(t *testing.T) {
	for _, r := range []string{"owner", "Owner", "OWNER"} {
		if !errors.Is(checkAssignable(r), ErrOwnerRole) {
			t.Fatalf("peran %q harus ditolak", r)
		}
	}
	if err := checkAssignable("employee"); err != nil {
		t.Fatalf("employee harus boleh: %v", err)
	}
}

func TestCheckRoleChange(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	cases := []struct {
		name             string
		actor, target    uuid.UUID
		current, newRole string
		want             error
	}{
		{"diri sendiri", a, a, "admin_hr", "employee", ErrSelfRole},
		{"target owner", a, b, "owner", "employee", ErrOwnerRole},
		{"jadikan owner", a, b, "employee", "owner", ErrOwnerRole},
		{"valid", a, b, "employee", "manager", nil},
	}
	for _, c := range cases {
		if err := checkRoleChange(c.actor, c.target, c.current, c.newRole); !errors.Is(err, c.want) {
			t.Errorf("%s: dapat %v, ingin %v", c.name, err, c.want)
		}
	}
}
