package payroll

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/employee"
	"eraya-hr/backend/internal/integration/ias"
)

type mFixture struct {
	app      *pgxpool.Pool
	co, acc  uuid.UUID
	emp      uuid.UUID
	svc      *Service
	teardown func()
}

// newMFixture: perusahaan + satu karyawan bergaji pokok 5 jt (tanpa BPJS) untuk uji item PRD prioritas M.
func newMFixture(t *testing.T, name string) *mFixture {
	t.Helper()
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
	app, err := db.Connect(ctx, appDSN)
	if err != nil {
		t.Fatal(err)
	}
	f := &mFixture{app: app}
	var orgID uuid.UUID
	if err := owner.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ($1) RETURNING id`, name).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	if err := owner.QueryRow(ctx, `INSERT INTO companies (organization_id, name) VALUES ($1,$2) RETURNING id`, orgID, name).Scan(&f.co); err != nil {
		t.Fatal(err)
	}
	if err := owner.QueryRow(ctx, `INSERT INTO accounts (email, name) VALUES ($1,'Akun M') RETURNING id`, uuid.NewString()+"@m.test").Scan(&f.acc); err != nil {
		t.Fatal(err)
	}
	f.teardown = func() {
		owner.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID)
		owner.Exec(ctx, `DELETE FROM accounts WHERE id=$1`, f.acc)
		owner.Close()
		app.Close()
	}
	if err := db.WithCompany(ctx, app, f.co, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, name, email, ptkp_status, join_date, status)
			VALUES ($1,'M001','Karyawan M','m@contoh.id','TK/0','2025-01-01','active') RETURNING id`, f.co).Scan(&f.emp); err != nil {
			return err
		}
		var compID uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO payroll_components (company_id, code, name, type, is_fixed, is_taxable)
			VALUES ($1,'GP','Gaji Pokok','earning',true,true) RETURNING id`, f.co).Scan(&compID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO employee_salary_components (company_id, employee_id, component_id, amount) VALUES ($1,$2,$3,5000000)`, f.co, f.emp, compID)
		return err
	}); err != nil {
		f.teardown()
		t.Fatalf("seed: %v", err)
	}
	f.svc = New(app, employee.New(app), nil, nil, nil)
	return f
}

func (f *mFixture) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if err := db.WithCompany(context.Background(), f.app, f.co, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), sql, args...)
		return err
	}); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func breakdownAmount(it Item, code string) int64 {
	var n int64
	for _, b := range it.Breakdown {
		if b.Code == code {
			n += b.Amount
		}
	}
	return n
}

// HR-ATT-07 / HR-PR-03: denda keterlambatan masuk potongan payroll bulanan.
func TestLateFinePayrollDB(t *testing.T) {
	f := newMFixture(t, "M Telat")
	defer f.teardown()
	ctx := context.Background()
	f.exec(t, `INSERT INTO attendance_settings (company_id, late_fine_per_event, late_fine_per_minute) VALUES ($1,10000,1000)`, f.co)
	f.exec(t, `INSERT INTO attendance_records (company_id, employee_id, date, check_in_at, late_minutes, check_in_status) VALUES
		($1,$2,'2026-10-05','2026-10-05 01:20:00+00',20,'late'), ($1,$2,'2026-10-06','2026-10-06 01:10:00+00',10,'late'), ($1,$2,'2026-10-07','2026-10-07 01:00:00+00',0,'on_time')`, f.co, f.emp)
	run, err := f.svc.CreateRun(ctx, f.co, f.acc, RunInput{Period: "2026-10"})
	if err != nil {
		t.Fatal(err)
	}
	d, err := f.svc.Calculate(ctx, f.co, f.acc, run.ID)
	if err != nil || len(d.Items) != 1 {
		t.Fatalf("hitung: %+v %v", d, err)
	}
	// 2 kejadian × 10.000 + 30 menit × 1.000 = 50.000.
	if got := breakdownAmount(d.Items[0], "TELAT"); got != 50_000 {
		t.Fatalf("denda telat harus 50000, dapat %d", got)
	}
}

// HR-PR-04: pembatalan payroll final mengembalikan kasbon & reimbursement, mengirim jurnal balik ke IAS,
// dan membuat run koreksi pada periode yang sama.
func TestCancelRunDB(t *testing.T) {
	f := newMFixture(t, "M Batal")
	defer f.teardown()
	ctx := context.Background()
	var posted []ias.JournalInput
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in ias.JournalInput
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &in)
		posted = append(posted, in)
		_, _ = w.Write([]byte(`{"id":"j-` + in.Ref + `","status":"draft","total":"0"}`))
	}))
	defer srv.Close()
	f.svc = New(f.app, employee.New(f.app), ias.New(ias.Config{BaseURL: srv.URL, KeyID: "k", Secret: "s"}), nil, nil)
	for _, k := range MappingKeys {
		f.exec(t, `INSERT INTO ias_account_mappings (company_id, key, account_code) VALUES ($1,$2,$3)`, f.co, k, "1"+k[:3])
	}
	var advID, reimbID uuid.UUID
	if err := db.WithCompany(ctx, f.app, f.co, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO cash_advances (company_id, employee_id, amount, monthly_deduction, remaining) VALUES ($1,$2,500000,500000,500000) RETURNING id`, f.co, f.emp).Scan(&advID); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO reimbursements (company_id, employee_id, category, expense_date, amount, status) VALUES ($1,$2,'transport','2026-09-05',75000,'approved') RETURNING id`, f.co, f.emp).Scan(&reimbID)
	}); err != nil {
		t.Fatal(err)
	}
	run, err := f.svc.CreateRun(ctx, f.co, f.acc, RunInput{Period: "2026-09"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Calculate(ctx, f.co, f.acc, run.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.CancelRun(ctx, f.co, f.acc, run.ID, CancelInput{Reason: "salah"}); err == nil {
		t.Fatal("run draft tidak boleh dibatalkan")
	}
	if _, err := f.svc.Finalize(ctx, f.co, f.acc, run.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.PostToIAS(ctx, f.co, f.acc, run.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.CreateRun(ctx, f.co, f.acc, RunInput{Period: "2026-09"}); err == nil {
		t.Fatal("run kedua periode sama harus ditolak selama run final masih berlaku")
	}
	res, err := f.svc.CancelRun(ctx, f.co, f.acc, run.ID, CancelInput{Reason: "gaji pokok salah", Recreate: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Cancelled.Status != "cancelled" || res.Cancelled.ReversalIASStatus != "draft" || res.Correction == nil || res.Correction.CorrectsRunID == nil || *res.Correction.CorrectsRunID != run.ID {
		t.Fatalf("hasil batal: %+v", res)
	}
	if len(posted) != 2 || posted[1].Ref != "PAYROLL/2026-09/RUN-001/BATAL" {
		t.Fatalf("jurnal IAS: %+v", posted)
	}
	// Jurnal balik = baris asli dengan debit/kredit ditukar.
	for i, l := range posted[1].Lines {
		if l.Debit != posted[0].Lines[i].Credit || l.Credit != posted[0].Lines[i].Debit {
			t.Fatalf("baris %d tidak dibalik: %+v vs %+v", i, l, posted[0].Lines[i])
		}
	}
	var remaining int64
	var status string
	var paid *uuid.UUID
	if err := db.WithCompany(ctx, f.app, f.co, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT remaining, status FROM cash_advances WHERE id=$1`, advID).Scan(&remaining, &status); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT paid_run_id FROM reimbursements WHERE id=$1`, reimbID).Scan(&paid)
	}); err != nil {
		t.Fatal(err)
	}
	if remaining != 500000 || status != "active" || paid != nil {
		t.Fatalf("kasbon/reimbursement tidak dikembalikan: remaining=%d status=%s paid=%v", remaining, status, paid)
	}
	if slips, err := f.svc.ListMyPayslips(ctx, f.co, f.acc); err == nil && len(slips) != 0 {
		t.Fatalf("slip run batal tidak boleh tampil: %d", len(slips))
	}
	d, err := f.svc.Calculate(ctx, f.co, f.acc, res.Correction.ID)
	if err != nil || len(d.Items) != 1 || breakdownAmount(d.Items[0], "KSB") <= 0 || breakdownAmount(d.Items[0], "RMB") != 75000 {
		t.Fatalf("run koreksi harus memotong kasbon & membayar reimbursement lagi: %+v %v", d.Items, err)
	}
}

// Honorarium bukan pegawai: DPP kumulatif per NIK, pembayaran mundur & hapus selain yang terakhir ditolak.
func TestHonorariumDB(t *testing.T) {
	f := newMFixture(t, "M Honor")
	defer f.teardown()
	ctx := context.Background()
	in := HonorariumInput{PayeeName: "dr. Tamu", PayeeNIK: "3374000000000001", PaymentDate: "2026-03-10", Description: "Narasumber", Gross: 100_000_000}
	a, err := f.svc.CreateHonorarium(ctx, f.co, f.acc, in)
	if err != nil || a.DPP != 50_000_000 || a.PPh21 != 2_500_000 || a.Net != 97_500_000 {
		t.Fatalf("pertama: %+v %v", a, err)
	}
	in.PaymentDate = "2026-04-10"
	b, err := f.svc.CreateHonorarium(ctx, f.co, f.acc, in)
	// DPP 50 jt + 50 jt: 10 jt × 5% + 40 jt × 15%.
	if err != nil || b.PPh21 != 500_000+6_000_000 {
		t.Fatalf("kedua: %+v %v", b, err)
	}
	in.PaymentDate = "2026-03-20"
	if _, err := f.svc.CreateHonorarium(ctx, f.co, f.acc, in); err == nil {
		t.Fatal("pembayaran mundur harus ditolak")
	}
	if err := f.svc.DeleteHonorarium(ctx, f.co, f.acc, a.ID); err == nil {
		t.Fatal("hapus selain pembayaran terakhir harus ditolak")
	}
	if err := f.svc.DeleteHonorarium(ctx, f.co, f.acc, b.ID); err != nil {
		t.Fatal(err)
	}
	if items, err := f.svc.ListHonorarium(ctx, f.co, "2026"); err != nil || len(items) != 1 {
		t.Fatalf("daftar: %+v %v", items, err)
	}
}

// HR-PR-05: PPh 26 dipisah dari PPh 21 di laporan ringkasan, per departemen, dan biaya tenaga kerja.
func TestReportPPh26SplitDB(t *testing.T) {
	f := newMFixture(t, "M PPh26")
	defer f.teardown()
	ctx := context.Background()
	f.exec(t, `UPDATE employees SET tax_residency='non_resident', pph26_rate=20 WHERE company_id=$1 AND id=$2`, f.co, f.emp)
	f.exec(t, `UPDATE employees SET join_date='2026-08-31' WHERE company_id=$1 AND id=$2`, f.co, f.emp) // tanpa potongan alpa
	run, err := f.svc.CreateRun(ctx, f.co, f.acc, RunInput{Period: "2026-08"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Calculate(ctx, f.co, f.acc, run.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Finalize(ctx, f.co, f.acc, run.ID); err != nil {
		t.Fatal(err)
	}
	sum, err := f.svc.ReportSummary(ctx, f.co, "2026")
	if err != nil || len(sum) != 1 || sum[0].PPh26 != 1_000_000 || sum[0].PPh != 0 {
		t.Fatalf("ringkasan: %+v %v", sum, err)
	}
	dept, err := f.svc.ReportByDepartment(ctx, f.co, "2026")
	if err != nil || len(dept) != 1 || dept[0].PPh26 != 1_000_000 || dept[0].PPh != 0 {
		t.Fatalf("departemen: %+v %v", dept, err)
	}
	cost, err := f.svc.ReportLaborCost(ctx, f.co, "2026")
	if err != nil || len(cost) != 1 || cost[0].PPh26 != 1_000_000 {
		t.Fatalf("biaya: %+v %v", cost, err)
	}
}

// Honorarium: nomor bukti potong berurutan, PDF bukti potong, jurnal IAS (bruto = PPh + neto), hapus diblok setelah terkirim.
func TestHonorariumBPAndIASDB(t *testing.T) {
	f := newMFixture(t, "M Honor IAS")
	defer f.teardown()
	ctx := context.Background()
	var posted []ias.JournalInput
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in ias.JournalInput
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &in)
		posted = append(posted, in)
		_, _ = w.Write([]byte(`{"id":"j1","status":"draft","total":"0"}`))
	}))
	defer srv.Close()
	f.svc = New(f.app, employee.New(f.app), ias.New(ias.Config{BaseURL: srv.URL, KeyID: "k", Secret: "s"}), nil, nil)
	in := HonorariumInput{PayeeName: "dr. Tamu", PayeeNIK: "3374000000000002", PaymentDate: "2026-05-02", Description: "Narasumber", Gross: 2_000_000}
	a, err := f.svc.CreateHonorarium(ctx, f.co, f.acc, in)
	if err != nil || a.BPNo != "BP21/2026/0001" || a.IASStatus != "none" {
		t.Fatalf("pertama: %+v %v", a, err)
	}
	in.PayeeNIK = "3374000000000003"
	b, err := f.svc.CreateHonorarium(ctx, f.co, f.acc, in)
	if err != nil || b.BPNo != "BP21/2026/0002" {
		t.Fatalf("kedua: %+v %v", b, err)
	}
	pdf, name, err := f.svc.HonorariumPDF(ctx, f.co, a.ID)
	if err != nil || !bytes.HasPrefix(pdf, []byte("%PDF")) || name == "" {
		t.Fatalf("pdf: %s %v", name, err)
	}
	if _, err := f.svc.PostHonorariumToIAS(ctx, f.co, f.acc, a.ID); err == nil {
		t.Fatal("tanpa mapping harus gagal")
	}
	for _, k := range []string{"expense_honorarium", "payable_tax", "payable_net"} {
		f.exec(t, `INSERT INTO ias_account_mappings (company_id, key, account_code) VALUES ($1,$2,$3)`, f.co, k, "1"+k[:4])
	}
	got, err := f.svc.PostHonorariumToIAS(ctx, f.co, f.acc, a.ID)
	if err != nil || got.IASStatus != "draft" || len(posted) != 1 || posted[0].Ref != "HONOR/BP21/2026/0001" {
		t.Fatalf("kirim IAS: %+v %v %+v", got, err, posted)
	}
	var debit, credit int64
	for _, l := range posted[0].Lines {
		debit, credit = debit+l.Debit, credit+l.Credit
	}
	if debit != credit || debit != a.Gross*100 {
		t.Fatalf("jurnal tidak seimbang: %d vs %d", debit, credit)
	}
	if _, err := f.svc.PostHonorariumToIAS(ctx, f.co, f.acc, a.ID); err == nil {
		t.Fatal("kirim ulang jurnal draft harus ditolak")
	}
	if err := f.svc.DeleteHonorarium(ctx, f.co, f.acc, a.ID); err == nil {
		t.Fatal("honorarium yang sudah dikirim ke IAS tidak boleh dihapus")
	}
}

// Centang "Kena pajak": dipakai saat hitung, dibekukan di slip final, dan dibaca masa Desember, 1721-A1, serta rekap PPh.
func TestNonTaxableComponentDB(t *testing.T) {
	f := newMFixture(t, "M Non Pajak")
	defer f.teardown()
	ctx := context.Background()
	f.exec(t, `UPDATE employees SET join_date='2026-10-31' WHERE company_id=$1 AND id=$2`, f.co, f.emp) // tanpa potongan alpa di Oktober
	f.exec(t, `UPDATE employee_salary_components SET amount=80000000 WHERE company_id=$1 AND employee_id=$2`, f.co, f.emp)
	off := false
	c, err := f.svc.CreateComponent(ctx, f.co, f.acc, ComponentInput{Code: "TR", Name: "Transport", Type: "earning", IsTaxable: &off})
	if err != nil {
		t.Fatal(err)
	}
	f.exec(t, `INSERT INTO employee_salary_components (company_id, employee_id, component_id, amount) VALUES ($1,$2,$3,2000000)`, f.co, f.emp, c.ID)
	calc := func(period string) (uuid.UUID, Item) {
		t.Helper()
		run, err := f.svc.CreateRun(ctx, f.co, f.acc, RunInput{Period: period})
		if err != nil {
			t.Fatal(err)
		}
		d, err := f.svc.Calculate(ctx, f.co, f.acc, run.ID)
		if err != nil || len(d.Items) != 1 {
			t.Fatalf("hitung: %+v %v", d, err)
		}
		return run.ID, d.Items[0]
	}
	runID, oct := calc("2026-10")
	if want, _ := PPh21TER("A", 80_000_000); oct.PPh21 != want || oct.EarningsTotal != 82_000_000 || oct.NetPay != 82_000_000-want {
		t.Fatalf("oktober: pph=%d mau %d, %+v", oct.PPh21, want, oct)
	}
	if _, err := f.svc.Finalize(ctx, f.co, f.acc, runID); err != nil {
		t.Fatal(err)
	}
	// Centang dinyalakan setelah Oktober final: slip lama tetap, Desember menghitungnya penuh.
	if _, err := f.svc.UpdateComponent(ctx, f.co, f.acc, c.ID, ComponentUpdate{Name: "Transport", IsFixed: true, IsTaxable: true, IsActive: true}); err != nil {
		t.Fatal(err)
	}
	if a1, err := f.svc.ListA1(ctx, f.co, "2026"); err != nil || len(a1) != 1 || a1[0].Gross != 80_000_000 {
		t.Fatalf("A1: %+v %v", a1, err)
	}
	if r, err := f.svc.ReportPPh21(ctx, f.co, "2026"); err != nil || len(r) != 1 || r[0].Gross != 80_000_000 {
		t.Fatalf("rekap PPh: %+v %v", r, err)
	}
	if r, err := f.svc.ReportPPh21ByWithholder(ctx, f.co, "2026"); err != nil || len(r) != 1 || r[0].Gross != 80_000_000 {
		t.Fatalf("rekap pemotong: %+v %v", r, err)
	}
	if _, dec := calc("2026-12"); dec.PPh21 != PPh21December("TK/0", 162_000_000, 0, oct.PPh21) {
		t.Fatalf("desember: pph=%d mau %d", dec.PPh21, PPh21December("TK/0", 162_000_000, 0, oct.PPh21))
	}
	var gp uuid.UUID
	if err := db.WithCompany(ctx, f.app, f.co, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT id FROM payroll_components WHERE company_id=$1 AND code='GP'`, f.co).Scan(&gp)
	}); err != nil {
		t.Fatal(err)
	}
	var ie *InputError
	if _, err := f.svc.UpdateComponent(ctx, f.co, f.acc, gp, ComponentUpdate{Name: "Gaji Pokok", IsFixed: true, IsActive: true}); !errors.As(err, &ie) {
		t.Fatalf("gaji pokok tidak kena pajak harus ditolak, dapat %v", err)
	}
}
