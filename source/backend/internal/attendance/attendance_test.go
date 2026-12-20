package attendance

import (
	"testing"
	"time"

	"eraya-hr/backend/internal/org"
)

func TestLateInfo(t *testing.T) {
	jak, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Skip("zona Asia/Jakarta tidak tersedia")
	}
	sh := &org.Shift{StartTime: "08:00", LateToleranceMinutes: 15}
	// 08:10 WIB masih dalam toleransi.
	in := time.Date(2026, 12, 19, 8, 10, 0, 0, jak)
	if late, status := lateInfo(sh, "2026-12-19", in); late != 0 || status != "on_time" {
		t.Fatalf("08:10 -> late=%d status=%s", late, status)
	}
	// 08:45 WIB terlambat 30 menit setelah toleransi.
	in = time.Date(2026, 12, 19, 8, 45, 0, 0, jak)
	if late, status := lateInfo(sh, "2026-12-19", in); late != 30 || status != "late" {
		t.Fatalf("08:45 -> late=%d status=%s", late, status)
	}
	// Tanpa shift: selalu tepat waktu.
	if late, status := lateInfo(nil, "2026-12-19", in); late != 0 || status != "on_time" {
		t.Fatalf("tanpa shift -> late=%d status=%s", late, status)
	}
}
