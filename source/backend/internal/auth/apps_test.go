package auth

import (
	"errors"
	"testing"

	"eraya-hr/backend/internal/rbac"
)

func TestCheckEntry(t *testing.T) {
	web := map[rbac.Perm]bool{{Module: "web", Action: "view"}: true}
	mobile := map[rbac.Perm]bool{{Module: "mobile", Action: "view"}: true}
	hr, ias, both, none := []string{AppHR}, []string{AppIAS}, []string{AppHR, AppIAS}, []string{}
	for _, c := range []struct {
		name    string
		role    string
		perms   map[rbac.Perm]bool
		apps    []string
		channel string
		want    error
	}{
		{"hr web", "manager", web, hr, ChannelWeb, nil},
		{"hr tanpa web:view", "employee", mobile, hr, ChannelWeb, ErrChannel},
		{"hr mobile", "employee", mobile, hr, ChannelMobile, nil},
		{"hanya ias di web", "employee", mobile, ias, ChannelWeb, nil},
		{"hanya ias di mobile", "employee", mobile, ias, ChannelMobile, ErrNoApp},
		{"owner tanpa hr di mobile", "owner", nil, ias, ChannelMobile, ErrNoApp},
		{"keduanya tanpa web:view tetap bisa ke portal", "employee", mobile, both, ChannelWeb, nil},
		{"keduanya tanpa mobile:view", "x", web, both, ChannelMobile, ErrChannel},
		{"tanpa aplikasi", "manager", web, none, ChannelWeb, ErrNoApp},
		{"tanpa aplikasi lewat SSO", "manager", web, none, "", ErrNoApp},
		{"SSO tidak cek kanal", "employee", mobile, hr, "", nil},
	} {
		if err := checkEntry(c.role, c.perms, c.apps, c.channel); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, err, c.want)
		}
	}
}
