package attendance

import "testing"

func TestParseTable(t *testing.T) {
	rows, issues := parseTable([][]string{
		{"\ufeffemployee_no", "employee_name", "date", "check_in", "check_out", "note"},
		{"E01", "Budi", "2026-12-01", "07:55", "17:05", ""},
		{"E02", "Ani", "2026-12-01", "22:00", "06:00", "malam"},
		{"E03", "X", "01/12/2026", "08:00", "", ""},
		{"E04", "Y", "2026-12-01", "", "", ""},
		{"", "", "", "", "", ""},
	})
	if len(rows) != 2 || len(issues) != 2 {
		t.Fatalf("rows=%d issues=%v", len(rows), issues)
	}
	if got := rows[0].CheckOut.Sub(*rows[0].CheckIn).Minutes(); got != 550 {
		t.Errorf("durasi E01 = %v menit", got)
	}
	if got := rows[1].CheckOut.Sub(*rows[1].CheckIn).Hours(); got != 8 {
		t.Errorf("shift malam harus +1 hari, durasi %v jam", got)
	}
	if rows[0].CheckIn.Format("2006-01-02T15:04Z07:00") != "2026-12-01T07:55+07:00" {
		t.Errorf("zona waktu salah: %v", rows[0].CheckIn)
	}
	if _, iss := parseTable([][]string{{"nama", "tanggal"}}); len(iss) != 1 {
		t.Error("tanpa kolom employee_no harus galat")
	}
}

func TestParseDeviceLog(t *testing.T) {
	log := "No,Waktu\n" +
		"   1\t2026-12-01 07:58:12\t1\t0\t1\t0\n" +
		"1\t2026-12-01 12:01:00\t1\t1\t1\t0\n" +
		"1\t2026-12-01 17:02:30\t1\t1\t1\t0\n" +
		"0002,2026/12/01 08:10\n" +
		"3,01/12/2026 08:00:00\n" +
		"rusak\n"
	rows, issues := parseDeviceLog(log)
	if len(issues) != 1 || issues[0].Row != 7 {
		t.Fatalf("issues = %v", issues)
	}
	if len(rows) != 3 {
		t.Fatalf("rows = %+v", rows)
	}
	r := rows[0]
	if r.EmployeeNo != "1" || r.Date != "2026-12-01" || r.CheckIn.Format("15:04") != "07:58" || r.CheckOut == nil || r.CheckOut.Format("15:04") != "17:02" {
		t.Errorf("baris PIN 1 salah: %+v", r)
	}
	if rows[1].EmployeeNo != "0002" || rows[1].CheckOut != nil {
		t.Errorf("satu pindaian = hanya masuk: %+v", rows[1])
	}
	if rows[2].CheckIn.Format("2006-01-02 15:04") != "2026-12-01 08:00" {
		t.Errorf("format dd/mm/yyyy: %+v", rows[2])
	}
}
