package payroll

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/db"
)

func issueNames(r RunReview, code string) []string {
	for _, i := range r.Issues {
		if i.Code == code {
			return i.Names
		}
	}
	return nil
}

func TestRunReviewAndDraftDB(t *testing.T) {
	f := newMFixture(t, "M Review")
	defer f.teardown()
	ctx := context.Background()
	f.exec(t, `INSERT INTO employees (company_id, employee_no, name, join_date, status) VALUES ($1,'R002','Tanpa Gaji','2026-01-01','active')`, f.co)
	f.exec(t, `INSERT INTO overtime_requests (company_id, employee_id, date, hours, reason) VALUES ($1,$2,'2026-05-10',2,'Tutup buku')`, f.co, f.emp)

	run := func(period string) RunDetail {
		t.Helper()
		r, err := f.svc.CreateRun(ctx, f.co, f.acc, RunInput{Period: period})
		if err != nil {
			t.Fatal(err)
		}
		d, err := f.svc.Calculate(ctx, f.co, f.acc, r.ID)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	april := run("2026-04")
	if _, _, err := f.svc.PayslipsZip(ctx, f.co, april.Run.ID); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("zip slip draft harus ditolak, dapat %v", err)
	}
	if _, err := f.svc.Finalize(ctx, f.co, f.acc, april.Run.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.DeleteRun(ctx, f.co, f.acc, april.Run.ID); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("run final tidak boleh dihapus, dapat %v", err)
	}
	data, _, err := f.svc.PayslipsZip(ctx, f.co, april.Run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if z, err := zip.NewReader(bytes.NewReader(data), int64(len(data))); err != nil || len(z.File) != 1 {
		t.Fatalf("isi zip salah: %v", err)
	}

	may := run("2026-05")
	rev, err := f.svc.ReviewRun(ctx, f.co, may.Run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if n := issueNames(rev, "no_salary"); len(n) != 1 || n[0] != "Tanpa Gaji" {
		t.Fatalf("no_salary: %+v", rev.Issues)
	}
	if len(issueNames(rev, "no_bank")) != 1 && len(issueNames(rev, "non_positive")) != 1 {
		t.Fatalf("no_bank: %+v", rev.Issues)
	}
	if len(issueNames(rev, "pending_overtime")) != 1 || len(issueNames(rev, "pending_leave")) != 0 {
		t.Fatalf("pending: %+v", rev.Issues)
	}
	if rev.PreviousPeriod != "2026-04" || len(rev.Previous) != 1 || rev.Previous[0].NetPay != april.Items[0].NetPay {
		t.Fatalf("pembanding: %+v", rev)
	}
	if err := f.svc.DeleteRun(ctx, f.co, f.acc, may.Run.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.GetRun(ctx, f.co, may.Run.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("draft harus terhapus, dapat %v", err)
	}

	// Nomor run tidak bentrok setelah draft di tengah dihapus (nomor slip memuatnya).
	var ids []uuid.UUID
	for range 3 {
		r, err := f.svc.CreateRun(ctx, f.co, f.acc, RunInput{Period: "2026-06", RunType: "extra"})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, r.ID)
	}
	if err := f.svc.DeleteRun(ctx, f.co, f.acc, ids[1]); err != nil {
		t.Fatal(err)
	}
	if r, err := f.svc.CreateRun(ctx, f.co, f.acc, RunInput{Period: "2026-06", RunType: "extra"}); err != nil || r.RunNo != "EXT-004" {
		t.Fatalf("nomor run: %s %v", r.RunNo, err)
	}
}

func TestSalaryAdjustDB(t *testing.T) {
	f := newMFixture(t, "M Gaji Massal")
	defer f.teardown()
	ctx := context.Background()
	var gp, tj, second uuid.UUID
	if err := db.WithCompany(ctx, f.app, f.co, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT id FROM payroll_components WHERE company_id=$1 AND code='GP'`, f.co).Scan(&gp); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, name, status) VALUES ($1,'S002','Kedua','active') RETURNING id`, f.co).Scan(&second)
	}); err != nil {
		t.Fatal(err)
	}
	c, err := f.svc.CreateComponent(ctx, f.co, f.acc, ComponentInput{Code: "TJ", Name: "Tunjangan", Type: "earning"})
	if err != nil {
		t.Fatal(err)
	}
	tj = c.ID
	both := []uuid.UUID{f.emp, second, uuid.New()}
	adjust := func(comp uuid.UUID, mode string, v float64, want int64) {
		t.Helper()
		if n, err := f.svc.AdjustSalaries(ctx, f.co, f.acc, SalaryAdjust{ComponentID: comp, EmployeeIDs: both, Mode: mode, Value: v}); err != nil || n != want {
			t.Fatalf("%s %v: n=%d err=%v", mode, v, n, err)
		}
	}
	amount := func(emp, comp uuid.UUID) int64 {
		t.Helper()
		l, err := f.svc.ListSalaries(ctx, f.co)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range l {
			if e.EmployeeID == emp {
				return e.Amounts[comp.String()]
			}
		}
		return -1
	}
	adjust(gp, "percent", 7.5, 1) // hanya yang punya gaji pokok
	if got := amount(f.emp, gp); got != 5_375_000 {
		t.Fatalf("naik 7,5%% = %d", got)
	}
	adjust(tj, "set", 300_000, 2) // karyawan perusahaan lain / tak dikenal diabaikan
	adjust(tj, "add", -400_000, 2)
	if got := amount(second, tj); got != 0 {
		t.Fatalf("tidak boleh negatif: %d", got)
	}
	adjust(tj, "set", 250_000, 2)
	for _, bad := range []SalaryAdjust{{gp, both, "percent", -100}, {gp, both, "set", 1.5}, {gp, nil, "set", 1}, {gp, both, "kali", 1}, {uuid.New(), both, "set", 1}} {
		var ie *InputError
		if _, err := f.svc.AdjustSalaries(ctx, f.co, f.acc, bad); !errors.As(err, &ie) {
			t.Fatalf("%+v harus ditolak, dapat %v", bad, err)
		}
	}

	// Komponen nonaktif tidak bisa dipilih, tetapi nominalnya tidak hilang saat gaji disimpan ulang.
	if _, err := f.svc.UpdateComponent(ctx, f.co, f.acc, tj, ComponentUpdate{Name: "Tunjangan lama", IsFixed: true, IsTaxable: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.SetSalary(ctx, f.co, f.acc, f.emp, []SalaryItemInput{{ComponentID: gp, Amount: 6_000_000}}); err != nil {
		t.Fatal(err)
	}
	if amount(f.emp, tj) != 250_000 || amount(f.emp, gp) != 6_000_000 {
		t.Fatalf("nominal setelah simpan: tj=%d gp=%d", amount(f.emp, tj), amount(f.emp, gp))
	}
	var ie *InputError
	if _, err := f.svc.UpdateComponent(ctx, f.co, f.acc, gp, ComponentUpdate{Name: "Gaji Pokok", IsFixed: true}); !errors.As(err, &ie) {
		t.Fatalf("gaji pokok nonaktif harus ditolak, dapat %v", err)
	}
}
