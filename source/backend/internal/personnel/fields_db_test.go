package personnel

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/db"
)

// TestEmployeeFieldsDB: definisi field khusus per perusahaan + nilai per karyawan (DB nyata).
func TestEmployeeFieldsDB(t *testing.T) {
	appDSN, ownerDSN := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_DATABASE_OWNER_URL")
	if appDSN == "" || ownerDSN == "" {
		t.Skip("TEST_DATABASE_URL / TEST_DATABASE_OWNER_URL not set")
	}
	ctx := context.Background()
	if err := db.Migrate(ctx, ownerDSN); err != nil {
		t.Fatal(err)
	}
	owner, err := db.Connect(ctx, ownerDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	app, err := db.Connect(ctx, appDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()

	var orgID, co uuid.UUID
	if err := owner.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('Field Org') RETURNING id`).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID)
	if err := owner.QueryRow(ctx, `INSERT INTO companies (organization_id, name) VALUES ($1,'Field Co') RETURNING id`, orgID).Scan(&co); err != nil {
		t.Fatal(err)
	}
	newAccount := func() uuid.UUID {
		var id uuid.UUID
		if err := owner.QueryRow(ctx, `INSERT INTO accounts (email, name) VALUES ($1,'Uji') RETURNING id`, uuid.NewString()+"@field.test").Scan(&id); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { owner.Exec(ctx, `DELETE FROM accounts WHERE id=$1`, id) })
		return id
	}
	acc, accEmp := newAccount(), newAccount()
	var empID, empOther uuid.UUID
	if err := db.WithCompany(ctx, app, co, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, name) VALUES ($1,'F001','Karyawan Field') RETURNING id`, co).Scan(&empID); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, name, account_id) VALUES ($1,'F002','Karyawan ESS',$2) RETURNING id`, co, accEmp).Scan(&empOther)
	}); err != nil {
		t.Fatal(err)
	}

	svc := New(app)
	gelar, err := svc.CreateFieldDef(ctx, co, acc, FieldDefInput{Key: "gelar", Label: "Gelar", FieldType: "text"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateFieldDef(ctx, co, acc, FieldDefInput{Key: "Gelar", Label: "Ganda", FieldType: "text"}); !errors.Is(err, ErrFieldConflict) {
		t.Fatalf("key ganda harus ErrFieldConflict, dapat %v", err)
	}
	spesialis, err := svc.CreateFieldDef(ctx, co, acc, FieldDefInput{Key: "spesialisasi", Label: "Spesialisasi", FieldType: "select", Options: []string{"Umum", "Anak", "Umum"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(spesialis.Options) != 2 {
		t.Fatalf("opsi pilihan harus dirapikan jadi 2, dapat %v", spesialis.Options)
	}
	if _, err := svc.CreateFieldDef(ctx, co, acc, FieldDefInput{Key: "kosong", Label: "Kosong", FieldType: "select"}); err == nil {
		t.Fatal("select tanpa opsi harus ditolak")
	}
	angka, err := svc.CreateFieldDef(ctx, co, acc, FieldDefInput{Key: "tahun_str", Label: "Tahun STR", FieldType: "number"})
	if err != nil {
		t.Fatal(err)
	}
	tanggal, err := svc.CreateFieldDef(ctx, co, acc, FieldDefInput{Key: "str_expiry", Label: "STR berlaku s.d.", FieldType: "date"})
	if err != nil {
		t.Fatal(err)
	}
	file, err := svc.CreateFieldDef(ctx, co, acc, FieldDefInput{Key: "sertifikat_str", Label: "Sertifikat STR", FieldType: "file"})
	if err != nil {
		t.Fatal(err)
	}
	sip, err := svc.CreateFieldDef(ctx, co, acc, FieldDefInput{Key: "sip_no", Label: "No. SIP", FieldType: "text", Required: true})
	if err != nil {
		t.Fatal(err)
	}

	// Wajib kosong → ditolak dan menyebut key field.
	var ie *InputError
	if _, err := svc.SetEmployeeFields(ctx, co, acc, empID, map[string]string{}); !errors.As(err, &ie) || ie.Fields["sip_no"] == "" {
		t.Fatalf("field wajib kosong harus InputError sip_no, dapat %v", err)
	}

	doc, err := svc.CreateDocument(ctx, co, acc, empID, DocumentInput{DocType: "sertifikat", Title: "STR", FileName: "str.pdf", Content: "data:application/pdf;base64,AAAA"})
	if err != nil {
		t.Fatal(err)
	}
	// Nilai salah tipe ditolak semua sekaligus.
	bad := map[string]string{
		sip.ID.String(): "123/SIP/2026", angka.ID.String(): "dua ribu", tanggal.ID.String(): "31-12-2026",
		spesialis.ID.String(): "Bedah", file.ID.String(): uuid.NewString(),
	}
	if _, err := svc.SetEmployeeFields(ctx, co, acc, empID, bad); !errors.As(err, &ie) || len(ie.Fields) != 4 {
		t.Fatalf("nilai salah harus 4 galat fields, dapat %v", err)
	}

	good := map[string]string{
		gelar.ID.String(): "S.Kep., Ns.", spesialis.ID.String(): "Umum", angka.ID.String(): "2026",
		tanggal.ID.String(): "2027-12-31", file.ID.String(): doc.ID.String(), sip.ID.String(): "123/SIP/2026",
	}
	vals, err := svc.SetEmployeeFields(ctx, co, acc, empID, good)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, v := range vals {
		got[v.Key] = v.Value
	}
	if len(vals) != 6 || got["gelar"] != "S.Kep., Ns." || got["spesialisasi"] != "Umum" || got["sertifikat_str"] != doc.ID.String() || got["sip_no"] != "123/SIP/2026" {
		t.Fatalf("nilai tersimpan salah: %+v", got)
	}

	// Matriks untuk kolom tambahan daftar karyawan: nilai tipe file = judul dokumen.
	m, err := svc.FieldMatrix(ctx, co)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Fields) != 6 || len(m.Values) != 1 || m.Values[empID.String()]["gelar"] != "S.Kep., Ns." || m.Values[empID.String()]["sertifikat_str"] != "STR" {
		t.Fatalf("matriks salah: fields=%d values=%+v", len(m.Fields), m.Values)
	}
	// Hapus dokumen → nilai field tipe file yang menunjuknya dikosongkan.
	if err := svc.DeleteDocument(ctx, co, acc, empID, doc.ID); err != nil {
		t.Fatal(err)
	}
	m, err = svc.FieldMatrix(ctx, co)
	if err != nil || m.Values[empID.String()]["sertifikat_str"] != "" {
		t.Fatalf("nilai file setelah dokumen dihapus harus kosong: %+v err=%v", m.Values, err)
	}

	// Update definisi: label & nonaktif; key/tipe tetap.
	inactive := false
	up, err := svc.UpdateFieldDef(ctx, co, acc, gelar.ID, FieldDefInput{Key: "dibuang", Label: "Gelar akademik", FieldType: "select", Active: &inactive})
	if err != nil {
		t.Fatal(err)
	}
	if up.Key != "gelar" || up.FieldType != "text" || up.Label != "Gelar akademik" || up.Active {
		t.Fatalf("update definisi salah: %+v", up)
	}
	vals, err = svc.EmployeeFields(ctx, co, empID)
	if err != nil {
		t.Fatal(err)
	}
	if len(vals) != 5 {
		t.Fatalf("field nonaktif harus tersembunyi: dapat %d field", len(vals))
	}
	all, err := svc.ListFieldDefs(ctx, co)
	if err != nil || len(all) != 6 {
		t.Fatalf("ListFieldDefs harus memuat 6 termasuk nonaktif: n=%d err=%v", len(all), err)
	}

	// Nilai kosong menghapus isian; field nonaktif tidak diubah.
	if _, err := svc.SetEmployeeFields(ctx, co, acc, empID, map[string]string{sip.ID.String(): "123/SIP/2026", angka.ID.String(): ""}); err != nil {
		t.Fatal(err)
	}
	vals, _ = svc.EmployeeFields(ctx, co, empID)
	for _, v := range vals {
		if v.Key == "tahun_str" && v.Value != "" {
			t.Fatalf("nilai kosong harus terhapus, dapat %q", v.Value)
		}
	}

	// Hapus definisi → nilai ikut hilang.
	if err := svc.DeleteFieldDef(ctx, co, acc, sip.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteFieldDef(ctx, co, acc, sip.ID); !errors.Is(err, ErrFieldNotFound) {
		t.Fatalf("hapus ulang harus ErrFieldNotFound, dapat %v", err)
	}
	var n int
	if err := db.WithCompany(ctx, app, co, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*) FROM employee_field_values WHERE company_id=$1 AND field_id=$2`, co, sip.ID).Scan(&n)
	}); err != nil || n != 0 {
		t.Fatalf("nilai field terhapus harus cascade: n=%d err=%v", n, err)
	}
}
