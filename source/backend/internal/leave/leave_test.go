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
