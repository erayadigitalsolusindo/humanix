package tracker

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eraya-hr/backend/internal/db"
)

// ESS "Tugas saya": daftar hanya tugas sendiri; status tugas karyawan lain tidak bisa diubah.
func TestMyTasksDB(t *testing.T) {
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

	var orgID, co, acc uuid.UUID
	if err := owner.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('ESS Task Org') RETURNING id`).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID)
	if err := owner.QueryRow(ctx, `INSERT INTO companies (organization_id, name) VALUES ($1,'ESS Task Co') RETURNING id`, orgID).Scan(&co); err != nil {
		t.Fatal(err)
	}
	if err := owner.QueryRow(ctx, `INSERT INTO accounts (email, name) VALUES ($1,'Uji') RETURNING id`, uuid.NewString()+"@esstask.test").Scan(&acc); err != nil {
		t.Fatal(err)
	}
	defer owner.Exec(ctx, `DELETE FROM accounts WHERE id=$1`, acc)
	var empA, empB uuid.UUID
	if err := db.WithCompany(ctx, app, co, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, name) VALUES ($1,'T001','A') RETURNING id`, co).Scan(&empA); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO employees (company_id, employee_no, name) VALUES ($1,'T002','B') RETURNING id`, co).Scan(&empB)
	}); err != nil {
		t.Fatal(err)
	}

	svc := New(app)
	taskA, err := svc.CreateTask(ctx, co, acc, TaskInput{Title: "Tugas A", AssignedEmployee: &empA})
	if err != nil {
		t.Fatal(err)
	}
	taskB, err := svc.CreateTask(ctx, co, acc, TaskInput{Title: "Tugas B", AssignedEmployee: &empB})
	if err != nil {
		t.Fatal(err)
	}

	mine, err := svc.ListMyTasks(ctx, co, empA, "")
	if err != nil || len(mine) != 1 || mine[0].ID != taskA.ID {
		t.Fatalf("tugas A: %+v err=%v", mine, err)
	}
	if _, err := svc.SetMyTaskStatus(ctx, co, acc, empA, taskB.ID, "done"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ubah tugas karyawan lain harus ErrNotFound, dapat %v", err)
	}
	var ie *InputError
	if _, err := svc.SetMyTaskStatus(ctx, co, acc, empA, taskA.ID, "selesai"); !errors.As(err, &ie) {
		t.Fatalf("status tidak dikenal harus InputError, dapat %v", err)
	}
	got, err := svc.SetMyTaskStatus(ctx, co, acc, empA, taskA.ID, "in_progress")
	if err != nil || got.Status != "in_progress" {
		t.Fatalf("ubah status: %+v err=%v", got, err)
	}
	if list, _ := svc.ListMyTasks(ctx, co, empA, "todo"); len(list) != 0 {
		t.Fatalf("filter todo harus kosong, dapat %+v", list)
	}
	if b, _ := svc.GetTask(ctx, co, taskB.ID); b.Status != "todo" {
		t.Fatalf("tugas B tidak boleh berubah: %+v", b)
	}
}
