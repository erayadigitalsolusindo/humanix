package auth

import (
	"errors"
	"net/http/httptest"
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

func TestIASChat(t *testing.T) {
	ias, hr := []string{AppIAS}, []string{AppHR}
	for _, c := range []struct {
		path, device string
		apps         []string
		want         bool
	}{
		{"/api/v1/me/erachat", "", ias, true},
		{"/api/v1/me/erachat/panel", "", ias, true},
		{"/api/v1/me/erachat", "", hr, false}, // tanpa web:view tetap ditolak
		{"/api/v1/me/erachat", "hp-1234567890", ias, false},
		{"/api/v1/me/erachatx", "", ias, false},
		{"/api/v1/erachat/community", "", ias, false},
		{"/api/v1/employees", "", ias, false},
	} {
		r := httptest.NewRequest("GET", c.path, nil)
		r.Header.Set("X-Device-ID", c.device)
		if got := iasChat(r, c.apps); got != c.want {
			t.Errorf("%s %v: got %v", c.path, c.apps, got)
		}
	}
}
