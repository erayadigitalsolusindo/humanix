package money

import "testing"

func TestFormat(t *testing.T) {
	cases := map[int64]string{
		0:          "Rp 0",
		1234567:    "Rp 1.234.567",
		-5000:      "-Rp 5.000",
		100:        "Rp 100",
		1000000000: "Rp 1.000.000.000",
	}
	for in, want := range cases {
		if got := Format(in); got != want {
			t.Errorf("Format(%d) = %q, mau %q", in, got, want)
		}
	}
}

func TestParse(t *testing.T) {
	for _, in := range []string{"Rp 1.234.567", "1.234.567", "Rp1.234.567"} {
		v, err := Parse(in)
		if err != nil || v != 1234567 {
			t.Errorf("Parse(%q) = %d, %v", in, v, err)
		}
	}
	if v, err := Parse("-5000"); err != nil || v != -5000 {
		t.Errorf("Parse(-5000) = %d, %v", v, err)
	}
	for _, bad := range []string{"", "abc", "1,5"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("Parse(%q) harus gagal", bad)
		}
	}
}
