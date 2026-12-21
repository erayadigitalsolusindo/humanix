package leave

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/db"
	"eraya-hr/backend/internal/employee"
)

// HR-LV-02: carry-over sisa cuti (maks hari + kedaluwarsa) dan penyesuaian manual masuk saldo.
func TestCarryOverDB(t *testing.T) {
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
	var orgID, co, acc, empID, ctID uuid.UUID
	if err := owner.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('Cuti Org') RETURNING id`).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID)
	if err := owner.QueryRow(ctx, `INSERT INTO companies (organization_id, name) VALUES ($1,'Cuti Co') RETURNING id`, orgID).Scan(&co); err != nil {
		t.Fatal(err)
	}
	if err := owner.QueryRow(ctx, `INSERT INTO accounts (email, name) VALUES ($1,'HR') RETURNING id`, uuid.NewString()+"@cuti.test").Scan(&acc); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM accounts WHERE id=$1`, acc)
	if err := db.WithCompany(ctx, app, co, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, name, status, join_date) VALUES ($1,'C1','Cuti','active','2025-01-01') RETURNING id`, co).Scan(&empID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO leave_types (company_id, code, name, annual_quota_days) VALUES ($1,'CT','Cuti Tahunan',12) RETURNING id`, co).Scan(&ctID); err != nil {
			return err
		}
		// 4 hari terpakai di 2030 → sisa 8.
		_, err := tx.Exec(ctx, `INSERT INTO leave_requests (company_id, employee_id, leave_type_id, start_date, end_date, days, reason, status) VALUES ($1,$2,$3,'2030-05-06','2030-05-09',4,'libur','approved')`, co, empID, ctID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	svc := New(app, employee.New(app))
	if _, err := svc.SetCarryOverRule(ctx, co, acc, ctID, CarryOverRule{MaxDays: 5, ExpiryMonths: 3}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ { // idempoten
		if n, err := svc.ProcessCarryOver(ctx, co, &acc, 2030); err != nil || n != 1 {
			t.Fatalf("carry-over: n=%d err=%v", n, err)
		}
	}
	if _, err := svc.CreateAdjustment(ctx, co, acc, AdjustmentInput{EmployeeID: empID, LeaveTypeID: ctID, Year: 2031, Days: 2, Note: "kompensasi lembur"}); err != nil {
		t.Fatal(err)
	}
	bal, err := svc.Balances(ctx, co, empID, 2031)
	if err != nil {
		t.Fatal(err)
	}
	var ct *Balance
	for i := range bal {
		if bal[i].Code == "CT" {
			ct = &bal[i]
		}
	}
	if ct == nil || ct.CarryOverDays != 5 || ct.AdjustmentDays != 2 || ct.RemainingDays != 19 || ct.CarryOverExpiresOn == nil || *ct.CarryOverExpiresOn != "2031-03-31" {
		t.Fatalf("saldo 2031: %+v", ct)
	}
	adj, err := svc.ListAdjustments(ctx, co, &empID, 2031)
	if err != nil || len(adj) != 2 {
		t.Fatalf("penyesuaian: %+v %v", adj, err)
	}
}
