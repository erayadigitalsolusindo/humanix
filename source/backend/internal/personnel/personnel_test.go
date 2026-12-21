package personnel

import "testing"

func TestSuggest(t *testing.T) {
	kids := func(n int, covered bool) []FamilyMember {
		var out []FamilyMember
		for range n {
			out = append(out, FamilyMember{Relation: "child", IsDependent: true, BPJSCovered: covered})
		}
		return out
	}
	spouse := FamilyMember{Relation: "spouse", BPJSCovered: true}
	parent := FamilyMember{Relation: "parent", IsDependent: true, BPJSCovered: true}
	cases := []struct {
		name      string
		items     []FamilyMember
		gender    string
		dep       int
		ptkp      string
		bpjsExtra int
	}{
		{"lajang", nil, "male", 0, "TK/0", 0},
		{"kawin 2 anak", append(kids(2, true), spouse), "male", 2, "K/2", 0},
		{"kawin 4 anak + ortu", append(append(kids(4, true), spouse), parent), "male", 5, "K/3", 2},
		{"wanita kawin", append(kids(1, true), spouse), "female", 1, "TK/0", 0},
		{"orang tua tunggal", kids(1, false), "female", 1, "TK/1", 0},
	}
	for _, c := range cases {
		dep, ptkp, extra := suggest(c.items, c.gender)
		if dep != c.dep || ptkp != c.ptkp || extra != c.bpjsExtra {
			t.Errorf("%s: dapat (%d,%s,%d), mau (%d,%s,%d)", c.name, dep, ptkp, extra, c.dep, c.ptkp, c.bpjsExtra)
		}
	}
}

func TestDocumentValidate(t *testing.T) {
	ok := DocumentInput{DocType: "ktp", Title: "KTP", FileName: "ktp.jpg", Content: "data:image/jpeg;base64,AAAA", IssuedOn: "2020-01-01", ExpiresOn: "2030-01-01"}
	if e := ok.validate(true); !e.OK() {
		t.Fatalf("input valid ditolak: %v", e)
	}
	bad := DocumentInput{DocType: "x", Title: "", FileName: "a.exe", Content: "data:text/html,<b>", IssuedOn: "2030-01-01", ExpiresOn: "2020-01-01"}
	e := bad.validate(true)
	for _, f := range []string{"doc_type", "title", "content", "expires_on"} {
		if _, has := e[f]; !has {
			t.Errorf("%s harus ditolak", f)
		}
	}
	// Ubah tanpa berkas baru: content boleh kosong.
	upd := DocumentInput{DocType: "npwp", Title: "NPWP"}
	if e := upd.validate(false); !e.OK() {
		t.Fatalf("ubah tanpa berkas ditolak: %v", e)
	}
	if n := approxBytes("data:image/png;base64,AAAAAAAA"); n != 6 {
		t.Fatalf("approxBytes = %d", n)
	}
}

func TestFamilyValidate(t *testing.T) {
	in := FamilyInput{Name: " Ani ", Relation: "Child", NIK: "123", Gender: "x"}
	e := in.validate()
	if _, has := e["nik"]; !has {
		t.Error("NIK bukan 16 digit harus ditolak")
	}
	if _, has := e["gender"]; !has {
		t.Error("gender tak dikenal harus ditolak")
	}
	if _, has := e["relation"]; has || in.Relation != "child" || in.Name != "Ani" {
		t.Errorf("normalisasi gagal: %+v %v", in, e)
	}
}
