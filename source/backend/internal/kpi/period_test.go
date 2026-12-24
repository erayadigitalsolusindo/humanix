package kpi

import "testing"

func TestPeriod(t *testing.T) {
	for _, c := range []struct{ in, from, to, prev string }{
		{"2026-01", "2026-01-01", "2026-01-31", "2025-12"},
		{"2026-q4", "2026-10-01", "2026-12-31", "2026-Q3"},
		{"2026-Q1", "2026-01-01", "2026-03-31", "2025-Q4"},
		{"2026-S2", "2026-07-01", "2026-12-31", "2026-S1"},
		{"2024", "2024-01-01", "2024-12-31", "2023"},
	} {
		s, ok := parsePeriod(c.in)
		if !ok || s.from.Format("2006-01-02") != c.from || s.to().Format("2006-01-02") != c.to || s.shift(-1).String() != c.prev {
			t.Errorf("%s: %v %v %v %v", c.in, ok, s.from, s.to(), s.shift(-1))
		}
	}
	for _, bad := range []string{"", "2026-13", "2026-Q5", "2026-S3", "Semester1"} {
		if _, ok := parsePeriod(bad); ok {
			t.Errorf("%q harus ditolak", bad)
		}
	}
}

func TestScoreOf(t *testing.T) {
	for _, c := range []struct {
		actual, target float64
		direction      string
		want           int
	}{
		{45, 50, "higher", 90}, {60, 50, "higher", 100}, {0, 50, "higher", 0},
		{2, 4, "lower", 100}, {5, 4, "lower", 80}, {0, 0, "lower", 100}, {1, 0, "lower", 0},
	} {
		if got := scoreOf(c.actual, c.target, c.direction); got != c.want {
			t.Errorf("scoreOf(%v,%v,%s) = %d, seharusnya %d", c.actual, c.target, c.direction, got, c.want)
		}
	}
}
