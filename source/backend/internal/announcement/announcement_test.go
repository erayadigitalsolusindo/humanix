package announcement

import "testing"

func TestInputValidate(t *testing.T) {
	ok := Input{Title: "Libur Natal", StartsOn: "2026-12-20", EndsOn: "2026-12-26"}
	if e := ok.validate(); !e.OK() {
		t.Fatalf("input valid ditolak: %v", e)
	}
	bad := Input{Title: "", StartsOn: "2026-12-20", EndsOn: "2026-12-01"}
	e := bad.validate()
	if _, has := e["title"]; !has {
		t.Fatal("judul kosong harus ditolak")
	}
	if _, has := e["ends_on"]; !has {
		t.Fatal("tanggal selesai sebelum mulai harus ditolak")
	}
}
