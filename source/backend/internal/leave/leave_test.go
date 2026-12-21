package leave

import (
	"testing"
	"time"
)

func TestYearPortionDays(t *testing.T) {
	parse := func(s string) time.Time {
		d, err := time.Parse("2006-01-02", s)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	// Cuti 29 Des 2026 – 4 Jan 2027: 3 hari di 2026, 4 hari di 2027.
	sd, ed := parse("2026-12-29"), parse("2027-01-04")
	if got := yearPortionDays(sd, ed, 2026); got != 3 {
		t.Fatalf("porsi 2026 = %d, ingin 3", got)
	}
	if got := yearPortionDays(sd, ed, 2027); got != 4 {
		t.Fatalf("porsi 2027 = %d, ingin 4", got)
	}
	if got := yearPortionDays(sd, ed, 2025); got != 0 {
		t.Fatalf("porsi 2025 = %d, ingin 0", got)
	}
	if got := yearPortionDays(sd, ed, 2028); got != 0 {
		t.Fatalf("porsi 2028 = %d, ingin 0", got)
	}
}

func TestChargeDays(t *testing.T) {
	d := func(s string) time.Time { v, _ := time.Parse("2006-01-02", s); return v }
	cases := []struct {
		dur        string
		start, end string
		year       int
		want       float64
	}{
		{"full", "2026-12-30", "2027-01-02", 2026, 2},
		{"full", "2026-12-30", "2027-01-02", 2027, 2},
		{"half_am", "2026-05-04", "2026-05-04", 2026, 0.5},
		{"half_pm", "2026-05-04", "2026-05-04", 2027, 0},
		{"late_arrival", "2026-05-04", "2026-05-04", 2026, 0},
		{"early_leave", "2026-05-04", "2026-05-04", 2026, 0},
	}
	for _, c := range cases {
		if got := chargeDays(c.dur, d(c.start), d(c.end), c.year); got != c.want {
			t.Errorf("%s %s..%s th %d = %v, mau %v", c.dur, c.start, c.end, c.year, got, c.want)
		}
	}
}
