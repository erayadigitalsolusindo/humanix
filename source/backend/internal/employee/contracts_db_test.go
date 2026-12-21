package employee

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/db"
)

// HR-EMP-03: lampiran PDF kontrak + pengingat kontrak berakhir (sekali kirim per kontrak).
func TestContractDocsAndRemindersDB(t *testing.T) {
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

	var orgID, co, acc, roleID, empID uuid.UUID
	if err := owner.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('Kontrak Org') RETURNING id`).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID)
	if err := owner.QueryRow(ctx, `INSERT INTO companies (organization_id, name) VALUES ($1,'Kontrak Co') RETURNING id`, orgID).Scan(&co); err != nil {
		t.Fatal(err)
	}
	email := uuid.NewString() + "@kontrak.test"
	if err := owner.QueryRow(ctx, `INSERT INTO accounts (email, name) VALUES ($1,'HR') RETURNING id`, email).Scan(&acc); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM accounts WHERE id=$1`, acc)
	if err := owner.QueryRow(ctx, `INSERT INTO roles (company_id, name, is_system) VALUES ($1,'admin_hr',true) RETURNING id`, co).Scan(&roleID); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id) VALUES ($1,$2,$3)`, co, acc, roleID); err != nil {
		t.Fatal(err)
	}
	if err := db.WithCompany(ctx, app, co, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, name, status) VALUES ($1,'K1','Kontrak Habis','active') RETURNING id`, co).Scan(&empID)
	}); err != nil {
		t.Fatal(err)
	}
	svc := New(app)
	today := time.Now().In(time.FixedZone("WIB", 7*3600))
	end := today.AddDate(0, 0, 10).Format("2006-01-02")
	if _, err := svc.CreateContract(ctx, co, acc, empID, ContractInput{ContractNo: "K-1", StartDate: "2026-01-01", EndDate: end, Attachment: "data:image/png;base64,AAAA"}); err == nil {
		t.Fatal("lampiran non-PDF harus ditolak")
	}
	c, err := svc.CreateContract(ctx, co, acc, empID, ContractInput{ContractNo: "K-1", StartDate: "2026-01-01", EndDate: end, Attachment: "data:application/pdf;base64,JVBERi0="})
	if err != nil || !c.HasAttachment {
		t.Fatalf("buat kontrak: %+v %v", c, err)
	}
	if a, err := svc.ContractAttachment(ctx, co, empID, c.ID); err != nil || a != "data:application/pdf;base64,JVBERi0=" {
		t.Fatalf("lampiran: %q %v", a, err)
	}
	list, err := svc.ExpiringContracts(ctx, co, 30)
	if err != nil || len(list) != 1 || list[0].DaysLeft != 10 {
		t.Fatalf("kontrak berakhir: %+v %v", list, err)
	}
	var to []string
	send := func(_ context.Context, addr, _, _ string) error { to = append(to, addr); return nil }
	if n, err := svc.SendContractReminders(ctx, co, time.Now(), send); err != nil || n != 1 || len(to) != 1 || to[0] != email {
		t.Fatalf("pengingat: n=%d to=%v err=%v", n, to, err)
	}
	if n, err := svc.SendContractReminders(ctx, co, time.Now(), send); err != nil || n != 0 {
		t.Fatalf("pengingat kedua harus 0: n=%d err=%v", n, err)
	}
	if err := svc.SetContractAttachment(ctx, co, acc, empID, c.ID, ""); err != nil {
		t.Fatal(err)
	}
	if a, _ := svc.ContractAttachment(ctx, co, empID, c.ID); a != "" {
		t.Fatal("lampiran harus terhapus")
	}
}
