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

func TestCalendarDays(t *testing.T) {
	first := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	days := calendarDays(first, nil, map[string]string{"2026-12-25": "Natal"}, map[string]string{"2026-12-02": "Cuti Tahunan"})
	if len(days) != 31 {
		t.Fatalf("Desember 31 hari, dapat %d", len(days))
	}
	if d := days[0]; d.Kind != "workday" { // Selasa
		t.Fatalf("1 Des harus workday, dapat %s", d.Kind)
	}
	if d := days[1]; d.LeaveType != "Cuti Tahunan" {
		t.Fatalf("2 Des harus cuti, dapat %+v", d)
	}
	if d := days[4]; d.Kind != "weekend" { // Sabtu 5 Des
		t.Fatalf("5 Des harus weekend, dapat %s", d.Kind)
	}
	if d := days[24]; d.Kind != "holiday" || d.HolidayName != "Natal" {
		t.Fatalf("25 Des harus libur Natal, dapat %+v", d)
	}
	// Shift Senin–Sabtu: Sabtu kerja, Minggu libur.
	days = calendarDays(first, []int{1, 2, 3, 4, 5, 6}, nil, nil)
	if days[4].Kind != "workday" || days[5].Kind != "weekend" {
		t.Fatalf("shift 6 hari: Sabtu=%s Minggu=%s", days[4].Kind, days[5].Kind)
	}
}

func TestWorkMinutesMinusBreaks(t *testing.T) {
	in := time.Date(2026, 12, 21, 1, 0, 0, 0, time.UTC)
	out := in.Add(8*time.Hour + 30*time.Second)
	if got := workMinutes(in, out, 0); got != 481 {
		t.Fatalf("tanpa istirahat = %d, mau 481", got)
	}
	if got := workMinutes(in, out, 45*time.Minute); got != 436 {
		t.Fatalf("istirahat 45 menit = %d, mau 436", got)
	}
	if got := workMinutes(in, out, 9*time.Hour); got != 0 {
		t.Fatalf("istirahat > durasi harus 0, dapat %d", got)
	}
}

func TestPunchOfflineCapturedAt(t *testing.T) {
	base := PunchInput{Latitude: -7, Longitude: 110, Selfie: "data:image/jpeg;base64,AA=="}
	at := func(d time.Duration) *time.Time { v := time.Now().Add(d); return &v }
	cases := []struct {
		name string
		at   *time.Time
		ok   bool
	}{
		{"online", nil, true},
		{"offline 3 jam lalu", at(-3 * time.Hour), true},
		{"masa depan", at(10 * time.Minute), false},
		{"lebih dari 24 jam", at(-25 * time.Hour), false},
	}
	for _, c := range cases {
		in := base
		in.CapturedAt = c.at
		if got := validatePunch(in).OK(); got != c.ok {
			t.Errorf("%s: OK=%v, mau %v", c.name, got, c.ok)
		}
	}
	in := base
	in.CapturedAt = at(-time.Hour)
	if when, src := punchTime(in); src != "mobile_offline" || !when.Equal(in.CapturedAt.UTC()) {
		t.Errorf("punchTime offline = %v %q", when, src)
	}
	if _, src := punchTime(base); src != "mobile" {
		t.Errorf("punchTime online source = %q", src)
	}
}

func TestAutoCheckoutTimes(t *testing.T) {
	jak, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Skip("zona Asia/Jakarta tidak tersedia")
	}
	st := Settings{AutoCheckoutGraceMinutes: 60, MaxWorkHours: 12}
	in := time.Date(2026, 12, 19, 8, 0, 0, 0, jak)
	sh := &org.Shift{EndTime: "17:00"}
	out, dl := autoCheckoutTimes("2026-12-19", in, sh, st)
	if !out.Equal(time.Date(2026, 12, 19, 17, 0, 0, 0, jak)) || !dl.Equal(time.Date(2026, 12, 19, 18, 0, 0, 0, jak)) {
		t.Fatalf("shift: out=%v deadline=%v", out, dl)
	}
	// Shift malam lewat tengah malam: akhir shift di hari berikutnya.
	night := &org.Shift{EndTime: "06:00", CrossesMidnight: true}
	in = time.Date(2026, 12, 19, 22, 0, 0, 0, jak)
	out, _ = autoCheckoutTimes("2026-12-19", in, night, st)
	if !out.Equal(time.Date(2026, 12, 20, 6, 0, 0, 0, jak)) {
		t.Fatalf("shift malam: out=%v", out)
	}
	// Tanpa shift: masuk + 12 jam.
	in = time.Date(2026, 12, 19, 9, 0, 0, 0, jak)
	out, dl = autoCheckoutTimes("2026-12-19", in, nil, st)
	if !out.Equal(in.Add(12*time.Hour)) || !dl.Equal(out) {
		t.Fatalf("tanpa shift: out=%v deadline=%v", out, dl)
	}
	// Batas jam kerja memotong shift yang lebih panjang.
	st.MaxWorkHours = 4
	in = time.Date(2026, 12, 19, 8, 0, 0, 0, jak)
	out, dl = autoCheckoutTimes("2026-12-19", in, sh, st)
	if !out.Equal(in.Add(4*time.Hour)) || !dl.Equal(out) {
		t.Fatalf("batas jam kerja: out=%v deadline=%v", out, dl)
	}
}
