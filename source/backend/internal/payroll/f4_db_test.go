package payroll

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/employee"
)

// F4: kas kecil (saldo & tolak saldo kurang), ekspor transfer bank run final, dan insentif live tracking di payroll.
func TestF4PettyCashBankTrackingDB(t *testing.T) {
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

	var orgID, co, acc, empID, compID uuid.UUID
	if err := owner.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('F4 Org') RETURNING id`).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID)
	if err := owner.QueryRow(ctx, `INSERT INTO companies (organization_id, name) VALUES ($1,'F4 Co') RETURNING id`, orgID).Scan(&co); err != nil {
		t.Fatal(err)
	}
	if err := owner.QueryRow(ctx, `INSERT INTO accounts (email, name) VALUES ($1,'Akun F4') RETURNING id`, uuid.NewString()+"@f4.test").Scan(&acc); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM accounts WHERE id=$1`, acc)

	if err := db.WithCompany(ctx, app, co, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, name, email, ptkp_status, join_date, status)
			VALUES ($1,'F4001','Karyawan F4','f4@contoh.id','TK/0','2026-01-01','active') RETURNING id`, co).Scan(&empID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO payroll_components (company_id, code, name, type, is_fixed, is_taxable)
			VALUES ($1,'GP','Gaji Pokok','earning',true,true) RETURNING id`, co).Scan(&compID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO employee_salary_components (company_id, employee_id, component_id, amount) VALUES ($1,$2,$3,5000000)`, co, empID, compID); err != nil {
			return err
		}
		// Insentif: 10,5 km x Rp1.000 = Rp10.500 + 1 kunjungan x Rp5.000 = Rp15.500.
		if _, err := tx.Exec(ctx, `INSERT INTO tracking_settings (company_id, incentive_per_km, incentive_per_visit) VALUES ($1,1000,5000)`, co); err != nil {
			return err
		}
		var sessID uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO tracking_sessions (company_id, employee_id, status, start_at, end_at, distance_m)
			VALUES ($1,$2,'ended','2026-10-10 01:00:00+00','2026-10-10 05:00:00+00',10500) RETURNING id`, co, empID).Scan(&sessID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO client_visits (company_id, employee_id, session_id, arrived_at, left_at, duration_min)
			VALUES ($1,$2,$3,'2026-10-12 02:00:00+00','2026-10-12 02:30:00+00',30)`, co, empID, sessID)
		return err
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	emSvc := employee.New(app)
	svc := New(app, emSvc, nil, nil, nil)

	// ---- Kas kecil ----
	pc, err := svc.CreatePettyCashAccount(ctx, co, acc, PettyCashAccountInput{Name: "Kas Kecil", Custodian: "Petugas", OpeningBalance: 1_000_000})
	if err != nil || pc.Balance != 1_000_000 {
		t.Fatalf("buat akun kas kecil: %+v err=%v", pc, err)
	}
	if _, err := svc.CreatePettyCashTxn(ctx, co, acc, pc.ID, PettyCashTxnInput{Type: "expense", Description: "ATK", Amount: 250_000}); err != nil {
		t.Fatalf("pengeluaran kas kecil: %v", err)
	}
	if _, err := svc.CreatePettyCashTxn(ctx, co, acc, pc.ID, PettyCashTxnInput{Type: "expense", Description: "Terlalu besar", Amount: 800_000}); !errors.Is(err, ErrInsufficientBalance) {
		t.Fatalf("pengeluaran melebihi saldo harus ErrInsufficientBalance, dapat %v", err)
	}
	if _, err := svc.CreatePettyCashTxn(ctx, co, acc, pc.ID, PettyCashTxnInput{Type: "topup", Description: "Top up", Amount: 500_000}); err != nil {
		t.Fatalf("top up kas kecil: %v", err)
	}
	accts, err := svc.ListPettyCashAccounts(ctx, co)
	if err != nil || len(accts) != 1 || accts[0].Balance != 1_250_000 {
		t.Fatalf("saldo kas kecil harus 1.250.000: %+v err=%v", accts, err)
	}
	txns, err := svc.ListPettyCashTxns(ctx, co, &pc.ID, "", "")
	if err != nil || len(txns) != 2 {
		t.Fatalf("mutasi kas kecil harus 2: %+v err=%v", txns, err)
	}

	// ---- Payroll + insentif live tracking ----
	run, err := svc.CreateRun(ctx, co, acc, RunInput{Period: "2026-10", RunType: "monthly"})
	if err != nil {
		t.Fatalf("buat run: %v", err)
	}
	if _, err := svc.BankTransfer(ctx, co, run.ID); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("transfer bank run draft harus ErrInvalidState, dapat %v", err)
	}
	detail, err := svc.Calculate(ctx, co, acc, run.ID)
	if err != nil || len(detail.Items) != 1 {
		t.Fatalf("hitung payroll: %+v err=%v", detail, err)
	}
	var ins int64
	for _, b := range detail.Items[0].Breakdown {
		if b.Code == "INS" {
			ins = b.Amount
			if b.Note != "10.5 km, 1 kunjungan" {
				t.Fatalf("catatan insentif salah: %q", b.Note)
			}
		}
	}
	if ins != 15_500 {
		t.Fatalf("insentif live tracking harus 15500, dapat %d", ins)
	}

	// ---- Transfer bank ----
	if _, err := svc.Finalize(ctx, co, acc, run.ID); err != nil {
		t.Fatalf("finalisasi: %v", err)
	}
	bt, err := svc.BankTransfer(ctx, co, run.ID)
	if err != nil || len(bt.Items) != 1 || bt.MissingCount != 1 || bt.Items[0].Complete {
		t.Fatalf("transfer bank tanpa rekening: %+v err=%v", bt, err)
	}
	if bt.Total != bt.Items[0].Amount || bt.Total <= 0 {
		t.Fatalf("total transfer salah: %+v", bt)
	}
	if err := db.WithCompany(ctx, app, co, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE employees SET bank_name='BCA', bank_account_no='1234567890', bank_account_name='Karyawan F4' WHERE company_id=$1 AND id=$2`, co, empID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	bt, err = svc.BankTransfer(ctx, co, run.ID)
	if err != nil || bt.MissingCount != 0 || !bt.Items[0].Complete || bt.Items[0].BankAccountNo != "1234567890" {
		t.Fatalf("transfer bank dengan rekening: %+v err=%v", bt, err)
	}
	rows := bankTransferRows(bt)
	if len(rows) != 1 || len(rows[0]) != 6 || rows[0][1] != "BCA" || rows[0][2] != "1234567890" {
		t.Fatalf("baris transfer bank salah: %+v", rows)
	}
}
