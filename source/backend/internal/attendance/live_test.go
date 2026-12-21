package attendance

import (
	"testing"
	"time"

	"eraya-hr/backend/internal/org"
)

func TestClassifyLive(t *testing.T) {
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	fresh, old := now.Add(-2*time.Minute), now.Add(-20*time.Minute)
	f := func(v float64) *float64 { return &v }
	locs := []org.Location{{Name: "Kantor", Latitude: -7.0500, Longitude: 110.4300, RadiusM: 100}}
	cases := []struct {
		name string
		p    LivePosition
		locs []org.Location
		want string
	}{
		{"tanpa posisi", LivePosition{}, locs, "no_signal"},
		{"dalam radius", LivePosition{Latitude: f(-7.0501), Longitude: f(110.4300), CapturedAt: &fresh}, locs, "on_site"},
		{"luar radius", LivePosition{Latitude: f(-7.0600), Longitude: f(110.4300), CapturedAt: &fresh}, locs, "off_site"},
		{"posisi lama", LivePosition{Latitude: f(-7.0501), Longitude: f(110.4300), CapturedAt: &old}, locs, "stale"},
		{"tanpa lokasi presensi", LivePosition{Latitude: f(-7.06), Longitude: f(110.43), CapturedAt: &fresh}, nil, "active"},
	}
	for _, c := range cases {
		classify(&c.p, c.locs, now)
		if c.p.Status != c.want {
			t.Errorf("%s: status %q, mau %q", c.name, c.p.Status, c.want)
		}
	}
}

func TestFaceVector(t *testing.T) {
	v := make([]float32, FaceDim)
	for i := range v {
		v[i] = float32(i%7) - 3
	}
	if !validEmbedding(v) || validEmbedding(v[:10]) || validEmbedding(make([]float32, FaceDim)) {
		t.Fatal("validasi embedding salah")
	}
	back := decodeVec(encodeVec(v))
	if c := cosine(v, back); c < 0.9999 {
		t.Fatalf("encode/decode merusak vektor, cosine %v", c)
	}
	neg := make([]float32, FaceDim)
	for i := range v {
		neg[i] = -v[i]
	}
	if cosine(v, neg) > -0.9999 {
		t.Fatal("cosine vektor berlawanan harus -1")
	}
}
